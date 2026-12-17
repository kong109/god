package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func closedFixture(t *testing.T) (entry, entry, entry) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", root)
	t.Setenv("GOD_ORIGIN", "")
	before := cfg
	t.Cleanup(func() { cfg = before })
	cfg = settings{Rex: filepath.Join(root, "rex"), Local: peer{ID: "home"}}
	script := `#!/bin/sh
test "$3" = target.resolve || exit 1
cat >/dev/null
echo '{"results":[
  {"query":"block:a","status":"not_found"},
  {"query":"block:b","status":"resolved","target":{"block_id":"block:b","window_id":"w"}},
  {"query":"block:c","status":"not_found","reason":"invalid"}
]}'
`
	if err := os.WriteFile(cfg.Rex, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	live := fixture("codex", "caller", "live", "")
	live.AtPlace.Block, live.AtPlace.Dir = "block:b", filepath.Join(root, "gone")
	child := fixture("pi", "worker", "closed", live.ID)
	child.Sender, child.AtPlace.Dir = "codex", root
	unknown := fixture("agy", "other", "unknown", "")
	unknown.AtPlace.Block, unknown.AtPlace.Dir = "block:c", live.AtPlace.Dir
	if err := updateBook(func(j *journal) error {
		j.Entries = []entry{live, child, unknown}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return live, child, unknown
}

func TestReviewWhenOnlyProtectedClosedEntriesRemain(t *testing.T) {
	live, child, unknown := closedFixture(t)
	d := homeView(live, child, unknown)
	d.refreshing = true // drive the review synchronously without a running application
	typeKeys(d, "X")
	if d.mode != confirmDelete {
		t.Fatalf("no option to clear the closed child: %s", d.status)
	}
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(40, 9)
	d.Draw(s)
	if text := helpText(s); !strings.Contains(text, "a include all closed") || strings.Contains(text, "y delete") {
		t.Fatal(text)
	}
	typeKeys(d, "a")
	d.Draw(s)
	if text := helpText(s); !strings.Contains(text, "y delete 1") || !strings.Contains(text, "Esc") {
		t.Fatal(text)
	}
	special(d, tcell.KeyEscape)
	typeKeys(d, "Xy")
	if j, err := loadBook(); err != nil || !slices.Equal(j.Entries, []entry{live, child, unknown}) {
		t.Fatal("cancel or default review changed protected history", err)
	}
	if d.mode == confirmDelete {
		special(d, tcell.KeyEscape)
	}
	typeKeys(d, "lXay")
	if j, err := loadBook(); err != nil || !slices.Equal(j.Entries, []entry{live, unknown}) {
		t.Fatal("only the confirmed closed child should be removed", err, d.status)
	}
}

func TestRecoverFromFilteredViews(t *testing.T) {
	e := fixture("codex", "saved", "p", "")
	e.AtPlace.Dir = t.TempDir()
	for _, keys := range []string{"t", "p", "tl", "pl", "tlhh"} {
		d := homeView(e)
		d.here = e.AtPlace
		typeKeys(d, keys)
		special(d, tcell.KeyEnter)
		if d.mode != confirmRecovery || d.draft.ID != e.ID {
			t.Errorf("%s: no recovery offered (%s)", keys, d.status)
		}
	}
	child := fixture("pi", "worker", "c", e.ID)
	child.AtPlace.Block = "block:child"
	child.Sender = "codex"
	d := homeView(e, child)
	typeKeys(d, "lhjj")
	special(d, tcell.KeyEnter)
	if d.mode != confirmRecovery || d.draft.ID != child.ID {
		t.Fatal("Enter on a closed contacted agent must recover that child")
	}
	if cmd, err := resumeCommand(entry{NoteAgent: "pi", Thread: "worker"}); err != nil || cmd[len(cmd)-1] != "worker" {
		t.Fatal("a conversation note should resume its own agent", err)
	}
}

func TestDashboardAutoPrunesOnlyMissingClosedHistory(t *testing.T) {
	live, child, unknown := closedFixture(t)
	gone := fixture("codex", "old", "gone", "")
	gone.AtPlace.Dir = live.AtPlace.Dir
	note := entry{ID: "note", Parent: gone.ID, AtPlace: gone.AtPlace}
	relative := fixture("codex", "relative", "relative", "")
	relative.AtPlace.Dir = "not-a-real-project"
	live.Parent, live.Sender = gone.ID, "codex"
	before := []entry{gone, note, live, child, unknown, relative}
	if err := updateBook(func(j *journal) error {
		j.Entries = before
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Reads on behalf of another host must not silently modify its journal.
	s, err := gatherFor("overview")
	if err != nil || len(s.Entries) != len(before) {
		t.Fatal("ordinary read changed history", err)
	}
	if len(s.Prunable) != 0 {
		t.Fatal("older dashboards only accept Prunable on a prune preview")
	}
	plan, err := s.planClosed(pruneMissing)
	if err != nil || len(plan["home"]) != 3 {
		t.Fatal("expected two deletions and one surviving child", plan, err)
	}
	if err := os.Mkdir(gone.AtPlace.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := plan.apply(pruneMissing); err == nil {
		t.Fatal("accepted a stale plan for a restored folder")
	}
	if err := os.Remove(gone.AtPlace.Dir); err != nil {
		t.Fatal(err)
	}
	s, _, err = dashboardOverview()
	if err != nil || len(s.Entries) != 4 {
		t.Fatal("dashboard still shows stale prompts or notes", len(s.Entries), err)
	}
	live.Parent = ""
	live.Revision++
	want := []entry{live, child, unknown, relative}
	if j, err := loadBook(); err != nil || !slices.Equal(j.Entries, want) {
		t.Fatal("changed a live, protected or uncertain record", err)
	}
	if _, msg, err := dashboardOverview(); err != nil || msg != "" {
		t.Fatal("repeat refresh should have nothing to do", msg, err)
	}
}

func TestPruneModesAcrossHosts(t *testing.T) {
	p := fixture("codex", "main", "p", "")
	c := fixture("pi", "child", "c", "p")
	c.AtPlace.Host = "other"
	w := fixture("agy", "worktree", "w", "c")
	w.AtPlace.Host = "other"
	s := snapshot{
		Entries:  []entry{p, c, w},
		Prunable: map[string]pruneReason{p.ID: mainCheckout, c.ID: missingDirectory},
		Closed:   map[string]pruneReason{w.ID: linkedWorktree},
	}
	for _, policy := range []prunePolicy{pruneDefault, pruneAllClosed, pruneMissing} {
		plan, err := s.planClosed(policy)
		if err != nil || (plan["home"]["p"].Reason == mainCheckout) != (policy != pruneMissing) ||
			plan["other"]["c"].Reason != missingDirectory ||
			(plan["other"]["w"].Reason == linkedWorktree) != (policy == pruneAllClosed) {
			t.Fatalf("wrong selection for %v: %v %v", policy, plan, err)
		}
		if _, ok := plan["other"]["w"]; !ok {
			t.Fatal("a surviving child must be unlinked")
		}
		offline := s
		offline.Offline = []string{"unreachable"}
		if _, err := offline.planClosed(policy); err == nil {
			t.Fatal("accepted offline prune")
		}
	}
}

func TestPruneClosedAcrossHosts(t *testing.T) {
	local := cfg.Local.ID
	parent := entry{ID: "p", Harness: "codex", AtPlace: location{Host: local, Block: "block:p", Dir: t.TempDir()}}
	note := entry{ID: "n", Parent: "p", AtPlace: parent.AtPlace}
	child := entry{ID: "c", Parent: "p", Harness: "agy", Sender: "codex", AtPlace: location{Host: "remote", Block: "block:c"}}
	moved := entry{ID: "m", Parent: "c", AtPlace: location{Host: "remote", Block: "block:old"}, Current: "block:new"}
	unknown := entry{ID: "u", AtPlace: location{Host: local, Block: "block:unverified"}}
	s := snapshot{Entries: []entry{parent, note, child, moved, unknown}, Prunable: map[string]pruneReason{"p": mainCheckout, "n": mainCheckout},
		Live: map[string]location{"block:c": child.AtPlace, "block:new": {Host: "remote"}}, Missing: map[string]bool{"c": true, "u": true}}
	d := desk{scope: paneScope}
	d.reviewClosed(s)
	if d.mode != confirmDelete || len(d.closed.selected()) != 2 {
		t.Fatal("expected global review", d.closed)
	}
	plan := d.closed.selected()
	if len(plan[local]) != 2 || plan[local]["n"].Reason != mainCheckout || plan[local]["p"].Reason != mainCheckout {
		t.Fatal("expected prompt and note even though directory exists")
	}
	if len(plan["remote"]) != 1 || plan["remote"]["c"].Reason != "" || plan["remote"]["c"].Parent != "p" {
		t.Fatal("live child must survive and lose its parent link")
	}
	j := journal{Entries: []entry{parent, note, unknown}}
	if err := j.pruneClosed(plan[local], s.Prunable); err != nil || !slices.Equal(j.Entries, []entry{unknown}) {
		t.Fatal("unexpected local deletion", err)
	}
	t.Cleanup(func() { cfg.Local.ID = local })
	cfg.Local.ID = "remote"
	j = journal{Entries: []entry{child, moved}}
	if err := j.pruneClosed(plan["remote"], nil); err != nil {
		t.Fatal(err)
	}
	child.Parent = ""
	child.Revision++
	if !slices.Equal(j.Entries, []entry{child, moved}) {
		t.Fatal("surviving branch changed")
	}
}

func TestPruneClosedRechecks(t *testing.T) {
	p := entry{ID: "p", AtPlace: location{Host: cfg.Local.ID, Block: "block:p"}}
	s := snapshot{Entries: []entry{p}, Prunable: map[string]pruneReason{"p": missingDirectory}}
	plan, err := s.planClosed(pruneDefault)
	if err != nil {
		t.Fatal(err)
	}
	s.Offline = []string{"missing host"}
	if _, err := s.planClosed(pruneDefault); err == nil {
		t.Fatal("offline prune")
	}
	for _, change := range []string{"live", "recovered", "edited", "child", "gone"} {
		t.Run(change, func(t *testing.T) {
			j := journal{Entries: []entry{p}}
			eligible := map[string]pruneReason{p.ID: missingDirectory}
			switch change {
			case "live":
				delete(eligible, p.ID)
			case "recovered":
				j.Entries[0].Current = "block:new"
			case "edited":
				j.Entries[0].Revision++
			case "child":
				j.Entries = append(j.Entries, entry{ID: "c", Parent: p.ID})
			case "gone":
				j.Entries = nil
			}
			before := slices.Clone(j.Entries)
			if err := j.pruneClosed(plan[cfg.Local.ID], eligible); err == nil || !slices.Equal(before, j.Entries) {
				t.Fatal("stale prune accepted")
			}
		})
	}
}

func TestPruneCheckoutClassification(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	primary := filepath.Join(root, "primary")
	linked := filepath.Join(root, "go-prune")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "--quiet", primary)
	git("-C", primary, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-m", "seed")
	git("-C", primary, "worktree", "add", "--detach", linked)
	defer git("-C", primary, "worktree", "remove", linked)
	for _, dir := range []string{primary, linked} {
		if err := os.Mkdir(filepath.Join(dir, "sub"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_DIR", filepath.Join(primary, ".git"))
	t.Setenv("GIT_WORK_TREE", primary)
	if w := checkout(context.Background(), filepath.Join(primary, "sub")); w.Project != "primary" || w.Tree != "" || w.Branch == "" || w.Subject != "seed" {
		t.Fatalf("nested checkout context %+v", w)
	}
	if w := checkout(context.Background(), filepath.Join(linked, "sub")); w.Project != "primary" || w.Tree != "go-prune" || !strings.HasPrefix(w.Branch, "detached ") || w.Subject != "seed" {
		t.Fatalf("detached worktree context %+v", w)
	}
	if w := checkout(context.Background(), root); w != (workspace{}) {
		t.Fatalf("inherited a repository for a plain folder %+v", w)
	}
	for dir, want := range map[string]pruneReason{
		primary: mainCheckout, filepath.Join(primary, "sub"): mainCheckout,
		linked: linkedWorktree, filepath.Join(linked, "sub"): linkedWorktree,
		root: otherDirectory, "": otherDirectory, "relative": otherDirectory,
		filepath.Join(root, "removed"): missingDirectory,
	} {
		if got := classifyDirectory(dir); got != want {
			t.Errorf("%s: got %q want %q", dir, got, want)
		}
	}
}
