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
)

// The primary checkout shares its Git directory with the common directory.
// Linked worktrees have a separate Git directory, even on the main branch.
func classifyDirectory(dir string) pruneReason {
	if !filepath.IsAbs(dir) {
		return ""
	}
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return missingDirectory
	}
	if err != nil || !info.IsDir() {
		return ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--is-inside-work-tree", "--absolute-git-dir", "--path-format=absolute", "--git-common-dir")
	// A dashboard launched from a Git hook can inherit another worktree.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(strings.ToUpper(v), "GIT_") })
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n"), "\n")
	if len(parts) == 3 && parts[0] == "true" && filepath.IsAbs(parts[1]) && parts[1] == parts[2] {
		return mainCheckout
	}
	return ""
}

// A live child keeps its sender and history even if its parent is pruned.
// Include link changes in the review so a new child invalidates the plan.
type pruneRow struct {
	Block, Parent string
	Revision      int
	Reason        pruneReason
}

type pruneGroup map[string]pruneRow
type closedPlan map[string]pruneGroup

var errReviewClosed = errors.New("history or blocks changed, press X to review again")

func (s snapshot) planClosed() (closedPlan, error) {
	if len(s.Offline) > 0 {
		return nil, errors.New("reconnect all hosts before pruning closed blocks")
	}
	remove := map[string]pruneReason{}
	for _, e := range s.Entries {
		if _, live := s.live(e); !live && e.pane() != "" && s.Prunable[e.ID] != "" {
			remove[e.ID] = s.Prunable[e.ID]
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
		plan[host][e.ID] = pruneRow{Block: e.pane(), Parent: e.Parent, Revision: e.Revision, Reason: remove[e.ID]}
	}
	return plan, nil
}

func (d *desk) reviewClosed(s snapshot) {
	plan, err := s.planClosed()
	if err != nil {
		d.status = err.Error()
		return
	}
	if len(plan) == 0 {
		d.status = "No closed entries eligible to prune"
		return
	}
	d.closed = plan
	d.mode = confirmDelete
}

func (plan closedPlan) summary() string {
	counts := map[pruneReason]int{}
	for _, group := range plan {
		for _, row := range group {
			counts[row.Reason]++
		}
	}
	text := fmt.Sprintf("Global · %d missing · %d main checkout", counts[missingDirectory], counts[mainCheckout])
	if n := counts[""]; n > 0 {
		text += fmt.Sprintf(" · keep and unlink %d", n)
	}
	return text
}

func (plan closedPlan) apply() error {
	now, err := gatherFor("prune-preview")
	if err != nil {
		return err
	}
	current, err := now.planClosed()
	if err != nil {
		return err
	}
	if !maps.EqualFunc(plan, current, maps.Equal[pruneGroup, pruneGroup]) {
		return errReviewClosed
	}
	for host, group := range plan {
		if _, err := call(host, request{Op: "prune-closed", Closed: group}); err != nil {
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
