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
