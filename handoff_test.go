package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func paneFixture(t *testing.T, parent, child string, start time.Time) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PSTACK_PANES_DIR", dir)
	run := filepath.Join(dir, "test-review")
	if err := os.Mkdir(run, 0700); err != nil {
		t.Fatal(err)
	}
	ref := func(block string) string {
		data, _ := json.Marshal(map[string]any{"kind": "pane", "v": 1, "blockId": block, "host": nil})
		return "rex:1:" + base64.RawURLEncoding.EncodeToString(data)
	}
	if err := saveJSON(filepath.Join(run, "state.json"), map[string]any{"name": "test-review", "mux": "rex", "run": run, "startedAt": start, "harness": "agy", "parent": map[string]string{"mux": "rex", "pane": ref(parent)}, "ids": map[string]string{"pane": ref(child)}}); err != nil {
		t.Fatal(err)
	}
	return "Read " + filepath.Join(run, "brief.md") + " and carry it out. Its last section is the pane protocol; follow it exactly."
}
func TestPaneLaunchLinksToOriginalPrompt(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	start := time.Now().UTC().Add(-time.Second)
	p := fixture("codex", "supervisor", "p", "")
	p.At = start.Add(-time.Minute)
	later := p
	later.ID = "later"
	later.At = start.Add(500 * time.Millisecond)
	child := location{Host: "home", Block: "block:worker"}
	text := paneFixture(t, p.pane(), child.Block, start)
	j := journal{}
	j.receive(p, "")
	j.receive(later, "")
	e, parent := decodePrompt("agy", map[string]any{"lastUserInput": text, "conversationId": "agent", "invocationNum": float64(0)}, child)
	j.receive(e, parent)
	got := j.find(e.ID)
	if got == nil || got.Parent != p.ID || got.Sender != "codex" {
		t.Fatalf("expected Codex parent p, got parent %q sender %q", got.Parent, got.Sender)
	}
}

func TestPaneLaunchDoesNotGuess(t *testing.T) {
	start := time.Now().UTC().Add(-time.Minute)
	p := fixture("codex", "supervisor", "parent", "")
	p.At = start.Add(-time.Second)
	text := paneFixture(t, p.pane(), "block:worker", start)
	child := location{Host: "home", Block: "block:other"}
	j := journal{}
	j.receive(p, "")
	e, _ := decodePrompt("agy", map[string]any{"lastUserInput": text, "conversationId": "worker"}, child)
	j.receive(e, "")
	if got := j.find(e.ID); got.Parent != "" || got.Sender != "?" {
		t.Fatal("linked copied or mismatched brief")
	}
	child.Block = "block:worker"
	if err := os.Remove(filepath.Join(os.Getenv("PSTACK_PANES_DIR"), "test-review", "state.json")); err != nil {
		t.Fatal(err)
	}
	e, _ = decodePrompt("agy", map[string]any{"lastUserInput": text, "conversationId": "worker"}, child)
	j.receive(e, "")
	if got := j.find(e.ID); got.Parent != "" || got.Sender != "?" {
		t.Fatal("invented a sender without launch evidence")
	}
}
func TestIgnoredPaneOrigin(t *testing.T) {
	start := time.Now().UTC().Add(-time.Minute)
	p := fixture("codex", "supervisor", "parent", "")
	p.At = start.Add(-time.Second)
	text := paneFixture(t, p.pane(), "block:worker", start)
	child := location{Host: "home", Block: "block:worker"}
	j := journal{}
	j.receive(p, "")
	j.applyIgnore(p.actor().Key, true, nil)
	e, _ := decodePrompt("agy", map[string]any{"lastUserInput": text, "conversationId": "worker"}, child)
	if j.receive(e, "") != "" || !j.ignored(e.actor().Key) {
		t.Fatal("recorded ignored worker")
	}
}
func TestExplicitHandoffWins(t *testing.T) {
	start := time.Now().UTC().Add(-time.Minute)
	p := fixture("codex", "supervisor", "parent", "")
	p.At = start.Add(-time.Second)
	text := paneFixture(t, p.pane(), "block:worker", start)
	child := location{Host: "home", Block: "block:worker"}
	j := journal{Pending: []pending{{ID: "delivery", Sender: "pi", Parent: "exact", Block: child.Block, Digest: digest(text), Until: time.Now().Add(time.Minute)}}}
	j.receive(p, "")
	e, _ := decodePrompt("agy", map[string]any{"lastUserInput": text, "conversationId": "worker"}, child)
	j.receive(e, "")
	if got := j.find("delivery"); got == nil || got.Sender != "pi" || got.Parent != "exact" {
		t.Fatal("overrode tracked send")
	}
}

func TestCustomLaunchAndRetry(t *testing.T) {
	start := time.Now().UTC().Add(-time.Second)
	p := fixture("codex", "supervisor", "p", "")
	p.At = start.Add(-time.Minute)
	loc := location{Host: "home", Block: "block:worker"}
	text := paneFixture(t, p.pane(), loc.Block, start)
	root := os.Getenv("PSTACK_PANES_DIR")
	t.Setenv("PSTACK_PANES_DIR", "")
	t.Setenv("HOME", root)
	j := journal{}
	j.receive(p, "")
	e, _ := decodePrompt("agy", map[string]any{"lastUserInput": text, "conversationId": "agent"}, loc)
	j.receive(e, "")
	if got := j.find(e.ID); got.Parent != p.ID || got.Sender != "codex" {
		t.Errorf("custom launch sender %q parent %q", got.Sender, got.Parent)
	}
	run := filepath.Join(root, "test-review")
	os.Remove(filepath.Join(run, "state.json"))
	retry := "Your last turn ended without " + filepath.Join(run, "result.md") + " or " + filepath.Join(run, "question.md") + ". Reread " + filepath.Join(run, "brief.md") + " and finish it: write your final report to result.md, or the blocking question to question.md."
	r, _ := decodePrompt("agy", map[string]any{"lastUserInput": retry, "conversationId": "agent"}, loc)
	j.receive(r, "")
	if got := j.find(r.ID); got.Parent != p.ID || got.Sender != "codex" {
		t.Errorf("retry sender %q parent %q", got.Sender, got.Parent)
	}
	r, _ = decodePrompt("agy", map[string]any{"lastUserInput": retry, "conversationId": "different"}, loc)
	j.receive(r, "")
	if got := j.find(r.ID); got.Parent != "" || got.Sender != "?" {
		t.Error("unverified retry should be unknown")
	}
}

func TestClaudeEnvelopes(t *testing.T) {
	for text, want := range map[string]string{
		`<agent-message from="reviewer">done</agent-message>`:                                                   "claude",
		`<task-notification><task-id>x</task-id><status>done</status><summary>ok</summary></task-notification>`: "system",
		`Explain <agent-message from="reviewer">done</agent-message>`:                                           "",
		`<task-notification>example</task-notification>`:                                                        "",
	} {
		e, _ := decodePrompt("claude", map[string]any{"prompt": text, "hook_event_name": "UserPromptSubmit"}, location{})
		if e.Sender != want {
			t.Errorf("sender %q, want %q", e.Sender, want)
		}
	}
}

func TestRepairSendersOnlyUntouchedCaptures(t *testing.T) {
	start := time.Now().UTC().Add(-time.Second)
	p := fixture("codex", "supervisor", "parent", "")
	p.At = start.Add(-time.Second)
	text := paneFixture(t, p.pane(), "block:worker", start)
	worker := entry{ID: "child", At: time.Now(), Harness: "agy", AtPlace: location{Host: "home", Block: "block:worker"}, Text: text, Summary: "short"}
	message := entry{ID: "msg", Harness: "claude", Text: `<agent-message from="reviewer">hello</agent-message>`}
	edited := message
	edited.ID, edited.Revision = "edited", 1
	note := entry{ID: "note", Text: text}
	explicit := worker
	explicit.ID, explicit.Parent, explicit.Sender = "delivery", "another", "pi"
	j := journal{Entries: []entry{p, worker, message, edited, note, explicit}}
	if got := j.repairSenders(); got != (repairs{linked: 1, agent: 1}) {
		t.Fatalf("unexpected repairs %+v", got)
	}
	worker.Revision, worker.Sender, worker.Parent = 1, "codex", "parent"
	message.Revision, message.Sender = 1, "claude"
	for i, want := range []entry{p, worker, message, edited, note, explicit} {
		if j.Entries[i] != want {
			t.Fatalf("unexpected change to %s", want.ID)
		}
	}
	if j.repairSenders() != (repairs{}) {
		t.Fatal("repair must be idempotent")
	}
}
