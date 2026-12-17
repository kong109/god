package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type pruneReason string

const (
	missingDirectory pruneReason = "missing"
	mainCheckout     pruneReason = "main"
	linkedWorktree   pruneReason = "worktree"
	otherDirectory   pruneReason = "other"
)

// The primary checkout shares its Git directory with the common directory.
// Linked worktrees have a separate Git directory, even on the main branch.
func classifyDirectory(dir string) pruneReason {
	if !filepath.IsAbs(dir) {
		return otherDirectory
	}
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return missingDirectory
	}
	if err != nil || !info.IsDir() {
		return otherDirectory
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree", "--absolute-git-dir", "--path-format=absolute", "--git-common-dir")
	// A dashboard launched from a Git hook can inherit another worktree.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(strings.ToUpper(v), "GIT_") })
	out, err := cmd.Output()
	if err != nil {
		return otherDirectory
	}
	parts := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n")
	if len(parts) != 3 || parts[0] != "true" || !filepath.IsAbs(parts[1]) || !filepath.IsAbs(parts[2]) {
		return otherDirectory
	}
	if parts[1] != parts[2] {
		return linkedWorktree
	}
	return mainCheckout
}

type prunePolicy int

const (
	pruneDefault prunePolicy = iota
	pruneAllClosed
	pruneMissing
)

// Use the same selection for review, revalidation and the final host write.
// Only a host-confirmed missing block can enter either of these maps.
func (s snapshot) eligible(policy prunePolicy) map[string]pruneReason {
	reasons := make(map[string]pruneReason, len(s.Closed))
	maps.Copy(reasons, s.Prunable) // Peers that predate expanded review.
	maps.Copy(reasons, s.Closed)
	maps.DeleteFunc(reasons, func(_ string, reason pruneReason) bool {
		switch reason {
		case missingDirectory:
			return false
		case mainCheckout:
			return policy == pruneMissing
		default:
			return policy != pruneAllClosed
		}
	})
	return reasons
}

// A live child keeps its sender and history even if its parent is pruned.
// Include link changes in the review so a new child invalidates the plan.
type pruneRow struct {
	Block, Parent string
	Revision      int
	Reason        pruneReason
	note          bool
}

type pruneGroup map[string]pruneRow
type closedPlan map[string]pruneGroup

var errReviewClosed = errors.New("history or blocks changed, press X to review again")

// Only the dashboard coordinates cleanup. A host answering a read or a
// preview cannot see children on its peers and must never delete on its own.
func dashboardOverview() (snapshot, string, error) {
	s, err := gatherFor("overview")
	if err != nil || len(s.Offline) != 0 || len(s.Closed) == 0 {
		return s, "", err
	}
	plan, err := s.planClosed(pruneMissing)
	if err != nil || len(plan) == 0 {
		return s, "", err
	}
	message := fmt.Sprintf("Cleared %d entries for closed panes with missing folders", len(s.Closed))
	if err := plan.apply(pruneMissing); err != nil {
		message = "Cleanup paused · " + err.Error()
	}
	// Re-read even after an interrupted write. Some hosts may have already
	// removed records or detached surviving children.
	s, err = gatherFor("overview")
	return s, message, err
}

func (s snapshot) planClosed(policy prunePolicy) (closedPlan, error) {
	if len(s.Offline) > 0 {
		return nil, errors.New("reconnect all hosts before pruning closed blocks")
	}
	remove := s.eligible(policy)
	for _, e := range s.Entries {
		if _, live := s.live(e); live || e.pane() == "" {
			delete(remove, e.ID)
		}
	}
	plan := closedPlan{}
	for _, e := range s.Entries {
		if remove[e.ID] == "" && remove[e.Parent] == "" {
			continue
		}
		host := e.AtPlace.Host
		if plan[host] == nil {
			plan[host] = pruneGroup{}
		}
		plan[host][e.ID] = pruneRow{Block: e.pane(), Parent: e.Parent, Revision: e.Revision, Reason: remove[e.ID], note: e.Harness == ""}
	}
	return plan, nil
}

type closedReview struct {
	normal, full closedPlan
	policy       prunePolicy
}

func (r *closedReview) selected() closedPlan {
	if r.policy == pruneAllClosed {
		return r.full
	}
	return r.normal
}

func (d *desk) reviewClosed(s snapshot) {
	full, err := s.planClosed(pruneAllClosed)
	if err != nil {
		d.status = err.Error()
		return
	}
	if len(full) == 0 {
		d.status = "No entries with confirmed closed panes"
		return
	}
	normal, _ := s.planClosed(pruneDefault)
	d.closed = &closedReview{normal: normal, full: full}
	d.mode = confirmDelete
}

func (plan closedPlan) apply(policy prunePolicy) error {
	now, err := gatherFor("prune-preview")
	if err != nil {
		return err
	}
	current, err := now.planClosed(policy)
	if err != nil {
		return err
	}
	if !maps.EqualFunc(plan, current, maps.Equal[pruneGroup, pruneGroup]) {
		return errReviewClosed
	}
	for host, group := range plan {
		if _, err := call(host, request{Op: "prune-closed", Closed: group, Policy: policy}); err != nil {
			p, _ := cfg.host(host)
			return fmt.Errorf("prune interrupted on %s, refresh and review: %w", p.Name, err)
		}
	}
	return nil
}

func (j *journal) pruneClosed(group pruneGroup, eligible map[string]pruneReason) error {
	checked := 0
	for _, e := range j.Entries {
		row, ok := group[e.ID]
		if !ok {
			if group[e.Parent].Reason != "" {
				return errReviewClosed
			}
			continue
		}
		if e.AtPlace.Host != cfg.Local.ID || e.Revision != row.Revision || e.Parent != row.Parent || e.pane() != row.Block {
			return errReviewClosed
		}
		if row.Reason != eligible[e.ID] || (row.Reason != "" && row.Block == "") {
			return errReviewClosed
		}
		checked++
	}
	if checked != len(group) {
		return errReviewClosed
	}
	j.Entries = slices.DeleteFunc(j.Entries, func(e entry) bool { return group[e.ID].Reason != "" })
	for i, e := range j.Entries {
		if _, ok := group[e.ID]; ok {
			j.Entries[i].Parent = ""
			j.Entries[i].Revision++
		}
	}
	return nil
}
