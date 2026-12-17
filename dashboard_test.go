package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestTraceAndLifecycle(t *testing.T) {
	loc := location{Block: "block:a", Host: "a", Tab: "t"}
	j := journal{}
	for _, h := range []string{"codex", "claude", "pi", "omp", "opencode", "agy"} {
		raw := map[string]any{"session_id": "chat", "prompt": "outer", "hook_event_name": "UserPromptSubmit"}
		e, p := decodePrompt(h, raw, loc)
		if e.Sender != "" || e.Harness != h || e.Text != "outer" {
			t.Fatal(h, e)
		}
		j.receive(e, p)
	}
	p := pending{ID: "handoff", Parent: j.Entries[0].ID, Sender: "codex", Block: "block:b", Digest: digest("test"), Until: time.Now().Add(time.Minute)}
	j.Pending = []pending{p}
	q := entry{ID: "a", Harness: "pi", AtPlace: loc, Text: "test"}
	j.receive(q, "")
	if len(j.Pending) != 1 {
		t.Fatal("wrong receiver consumed pending handoff")
	}
	q.AtPlace.Block = p.Block
	j.receive(q, "")
	child := j.find("handoff")
	if child == nil || child.Parent != p.Parent || child.Sender != "codex" || len(j.Pending) != 0 {
		t.Fatal("missing handoff")
	}
	changed := *child
	changed.Complete = true
	changed.Text = "overwritten"
	if err := j.change(changed); err != nil || child.Text != "test" || j.find(p.Parent).Complete {
		t.Fatal("wrong completion behavior")
	}
	if j.change(changed) == nil {
		t.Fatal("stale change accepted")
	}
	j.Paused = true
	j.receive(entry{ID: "ignored"}, "")
	if j.find("ignored") != nil {
		t.Fatal("pause ignored")
	}
}
func TestTreeScopesAndPrune(t *testing.T) {
	l := location{Host: "h", Tab: "t", Block: "a"}
	p := entry{ID: "1", Harness: "codex", Thread: "chat", AtPlace: l}
	p2 := p
	p2.ID = "2"
	c := entry{ID: "3", Harness: "pi", Sender: "codex", Parent: "1", AtPlace: location{Host: "other", Block: "c"}}
	c2 := c
	c2.ID = "4"
	c2.Parent = "2"
	n := entry{ID: "5", Parent: "3", AtPlace: c.AtPlace, Text: "a note"}
	d := desk{editor: tview.NewTextArea(), here: l, data: snapshot{Entries: []entry{p, p2, c, c2, n}, Missing: map[string]bool{"1": true, "3": true, "5": true}}}
	d.rebuild()
	if len(d.agents) != 1 || len(d.menus) != 1 || len(d.entryList()) != 2 || len(d.menus[0].contacts) != 1 {
		t.Fatal("one root conversation, two prompts, one contacted agent expected")
	}
	press := func(c rune) { d.key(tcell.NewEventKey(tcell.KeyRune, c, 0)) }
	press('l')
	press('j')
	if d.current().ID != "" || d.menus[0].pos != notesItem {
		t.Fatal("parent notes should be empty")
	}
	press('j')
	if len(d.menus) != 2 || d.current().ID != "3" || len(d.entryList()) != 2 {
		t.Fatal("expected nested prompts")
	}
	press('l')
	press('j')
	if d.current().ID != "5" || len(d.entryList()) != 1 {
		t.Fatal("expected child annotation")
	}
	press('l')
	if !d.inList {
		t.Fatal("expected focus in child notes")
	}
	d.reset(globalScope)
	d.all = true
	d.rebuild()
	if len(d.agents) != 2 || len(d.agents[0].prompts) != 2 || len(d.agents[1].prompts) != 2 || len(d.agents[1].notes) != 1 {
		t.Fatal("all inputs should group each conversation and its notes")
	}
	if !d.data.canPrune("1") || len(d.data.branch("1")) != 3 {
		t.Fatal("prune tree")
	}
	d.data.Live = map[string]location{"c": {Host: "other", Tab: "new"}}
	if d.data.canPrune("1") {
		t.Fatal("pruning active children")
	}
	d.data.Offline = []string{"offline"}
	d.data.Live = nil
	if d.data.canPrune("1") {
		t.Fatal("pruning offline")
	}
}
func TestHookRegistration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks.json")
	if err := os.WriteFile(path, []byte(`{"hooks":{"UserPromptSubmit":[{"hooks":[{"command":"existing"}]}]},"test":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := hookConfig(path, "codex", "/path with spaces/god-notes"); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(path)
	var c struct {
		Test  bool
		Hooks map[string][]any
	}
	if err := json.Unmarshal(b, &c); err != nil || !c.Test || len(c.Hooks["UserPromptSubmit"]) != 2 {
		t.Fatal("duplicate or damaged config")
	}
}
func TestRexRecoveryCommands(t *testing.T) {
	for h, icon := range icons {
		if icon == "?" {
			continue
		}
		cmd, err := resumeCommand(entry{Harness: h, Thread: "exact-session"})
		if err != nil || cmd[len(cmd)-1] != "exact-session" {
			t.Fatal(h, cmd, err)
		}
		if _, err = resumeCommand(entry{Harness: h, Thread: "--last"}); err == nil {
			t.Fatal("invalid argument accepted")
		}
	}
}

func TestDeleteReviewRevalidatesRemoteChildren(t *testing.T) {
	p := entry{ID: "prompt", AtPlace: location{Host: "a"}}
	child := entry{ID: "child", Parent: p.ID, AtPlace: location{Host: "b", Block: "block:2"}}
	selection := []entry{p, child}
	s := snapshot{Entries: slices.Clone(selection), Missing: map[string]bool{"prompt": true, "child": true}}
	if err := s.verifyRemoval(selection, true); err != nil {
		t.Fatal(err)
	}
	if err := s.verifyRemoval(selection[:1], false); err == nil {
		t.Fatal("orphaned remote child")
	}
	s.Missing["child"] = false
	if err := s.verifyRemoval(selection, true); err == nil {
		t.Fatal("pruned restored directory")
	}
	s.Entries[1].Revision++
	if err := s.verifyRemoval(selection, false); err == nil {
		t.Fatal("deleted after concurrent change")
	}
	s.Entries[1].Revision--
	s.Offline = []string{"c"}
	if err := s.verifyRemoval(selection, false); err == nil {
		t.Fatal("deleted without all hosts")
	}
}

func TestMissingDirectoryPrune(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", root)
	path := filepath.Join(root, "worktree")
	e := entry{ID: "p", AtPlace: location{Host: cfg.Local.ID, Dir: path}}
	if err := updateBook(func(j *journal) error { j.Entries = []entry{e}; return nil }); err != nil {
		t.Fatal(err)
	}
	s, err := snapshotHere()
	if err != nil || !s.canPrune(e.ID) {
		t.Fatal("missing directory not detected", err)
	}
	if err = os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err = removeRecords(s.Entries, true); err == nil {
		t.Fatal("pruned restored path")
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = removeRecords(s.Entries, true); err != nil {
		t.Fatal(err)
	}
	j, err := loadBook()
	if err != nil || len(j.Entries) != 0 {
		t.Fatal("failed to prune", err)
	}
}

func TestAgentSources(t *testing.T) {
	loc := location{Host: "a"}
	child, p := decodePrompt("agy", map[string]any{"lastUserInput": "child", "conversationId": "child", "rootConversationId": "root"}, loc)
	if p != "root" || child.Sender != "agy" {
		t.Fatal("unrecognized Antigravity delegation")
	}
	top, p := decodePrompt("agy", map[string]any{"lastUserInput": "top", "conversationId": "root", "rootConversationId": "root"}, loc)
	if p != "" || top.Sender != "" {
		t.Fatal("top-level prompt misclassified")
	}
	unknown, _ := decodePrompt("pi", map[string]any{"prompt": "rpc", "source": "rpc"}, loc)
	if unknown.Sender != "?" {
		t.Fatal("ambiguous prompt classified as human")
	}
	j := journal{}
	j.receive(top, "")
	j.receive(child, "root")
	if j.find(child.ID).Parent != top.ID {
		t.Fatal("missing conversation link")
	}
}

func TestMovedAndIncoming(t *testing.T) {
	loc := location{Tab: "t", Host: "a", Block: "b"}
	e := entry{ID: "incoming", Sender: "claude", Harness: "pi", AtPlace: loc}
	d := desk{scope: paneScope, here: loc, editor: tview.NewTextArea(), data: snapshot{Entries: []entry{e}, Live: map[string]location{"b": {Tab: "other", Host: "a"}}}}
	d.rebuild()
	if !d.incoming || d.current().ID != e.ID {
		t.Fatal("no incoming work")
	}
	d.reset(tabScope)
	if d.rowState(e) != "moved" {
		t.Fatal("must dim moved pane")
	}
	d.reset(globalScope)
	if d.rowState(e) != "" {
		t.Fatal("moved pane unavailable globally")
	}
}

func TestSenderVisibility(t *testing.T) {
	loc := location{Host: "h", Tab: "t", Block: "block:a"}
	p := entry{ID: "parent", AtPlace: loc, Thread: "chat", Harness: "codex"}
	next := p
	next.ID = "next"
	child := entry{ID: "worker", AtPlace: loc, Sender: "codex", Parent: p.ID, Harness: "agy"}
	d := desk{editor: tview.NewTextArea(), here: loc, data: snapshot{Entries: []entry{child, next, p}}}
	d.rebuild()
	if d.hidden != 1 || !d.branches()[p.ID] || d.branches()[next.ID] || d.current().route() != "me → codex" {
		t.Fatal("missing Mine indicator")
	}
	if len(d.menus[0].contacts) != 1 || d.menus[0].contacts[0].prompts[0].route() != "codex → agy" {
		t.Fatal("missing conversation branch")
	}
	d.key(tcell.NewEventKey(tcell.KeyRune, 'b', 0))
	if len(d.menus[0].contacts) != 0 {
		t.Fatal("expected only contacts for selected prompt")
	}
	d.key(tcell.NewEventKey(tcell.KeyRune, 'b', 0))
	d.key(tcell.NewEventKey(tcell.KeyRune, 'a', 0))
	if d.hidden != 0 || len(d.agents) != 2 || len(d.cols[0].rows) != 2 {
		t.Fatal("all inputs filter")
	}
}
