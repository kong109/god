package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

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
	if d.mode != confirmDelete || len(d.closed) != 2 || !strings.Contains(d.closed.summary(), "2 main checkout") {
		t.Fatal("expected global review", d.closed)
	}
	if len(d.closed[local]) != 2 || d.closed[local]["n"].Reason != mainCheckout || d.closed[local]["p"].Reason != mainCheckout {
		t.Fatal("expected prompt and note even though directory exists")
	}
	if len(d.closed["remote"]) != 1 || d.closed["remote"]["c"].Reason != "" || d.closed["remote"]["c"].Parent != "p" {
		t.Fatal("live child must survive and lose its parent link")
	}
	j := journal{Entries: []entry{parent, note, unknown}}
	if err := j.pruneClosed(d.closed[local], s.Prunable); err != nil || !slices.Equal(j.Entries, []entry{unknown}) {
		t.Fatal("unexpected local deletion", err)
	}
	t.Cleanup(func() { cfg.Local.ID = local })
	cfg.Local.ID = "remote"
	j = journal{Entries: []entry{child, moved}}
	if err := j.pruneClosed(d.closed["remote"], nil); err != nil {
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
	plan, err := s.planClosed()
	if err != nil {
		t.Fatal(err)
	}
	s.Offline = []string{"missing host"}
	if _, err := s.planClosed(); err == nil {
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
		linked: "", filepath.Join(linked, "sub"): "", root: "", "": "", "relative": "",
		filepath.Join(root, "removed"): missingDirectory,
	} {
		if got := classifyDirectory(dir); got != want {
			t.Errorf("%s: got %q want %q", dir, got, want)
		}
	}
}
