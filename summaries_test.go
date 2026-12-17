package main

import (
	"encoding/json"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"slices"
	"strings"
	"testing"
)

func TestSummaryBoundary(t *testing.T) {
	p := preferences{Model: "test-model", Effort: "low"}
	args := summaryArgs(p)
	for _, arg := range []string{"read-only", "--ephemeral", "--ignore-user-config", "web_search=disabled", "features.shell_tool=false", "features.apps=false", "features.hooks=false", "features.multi_agent=false", "features.plugins=false", "features.computer_use=false", "--output-schema", "model_reasoning_effort=low", "test-model"} {
		if !slices.Contains(args, arg) {
			t.Fatal("missing", arg)
		}
	}
	if args[len(args)-1] != "-" {
		t.Fatal("must take prompts only over stdin")
	}
	p.Model = "bad & other-command"
	if p.validate() == nil {
		t.Fatal("accepted command characters")
	}
	event := func(text string) string {
		b, _ := json.Marshal(map[string]any{"type": "item.completed", "item": map[string]string{"type": "agent_message", "text": text}})
		return string(b)
	}
	msg := event(`{"summary":"Fix the render bug."}`)
	done := `{"type":"turn.completed"}`
	if out, err := summaryOutput([]byte(msg + done)); err != nil || out != "Fix the render bug." {
		t.Fatal(out, err)
	}
	for _, bad := range []string{msg, done, "junk", msg + msg + done, event("unstructured") + done, `{"type":"item.started","item":{"type":"command_execution"}}` + msg + done, event(`{"summary":"\u001b[2J"}`) + done} {
		if _, err := summaryOutput([]byte(bad)); err == nil {
			t.Fatal("accepted unexpected events", bad)
		}
	}
}
func TestDetailsToggle(t *testing.T) {
	e := fixture("codex", "a", "one", "")
	e.Summary = "Short version"
	other := fixture("pi", "b", "two", "")
	other.Summary = "Another summary"
	d := desk{editor: tview.NewTextArea(), here: e.AtPlace, data: snapshot{Entries: []entry{e, fixture("agy", "c", "pending", ""), other}}}
	d.rebuild()
	if d.editor.GetText() != e.Summary {
		t.Fatal("summary not displayed")
	}
	d.key(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
	if d.editor.GetText() != e.Text {
		t.Fatal("missing original")
	}
	d.moveAgent(1)
	d.moveAgent(1)
	d.reset(globalScope)
	if d.editor.GetText() != other.Text {
		t.Fatal("details did not persist through navigation")
	}
	d.key(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
	if d.editor.GetText() != other.Summary {
		t.Fatal("could not switch back from a different node")
	}
	d.moveAgent(-2)
	if d.editor.GetText() != e.Summary {
		t.Fatal("summary preference did not persist")
	}
}
func TestLogoPlacements(t *testing.T) {
	mask := make([]byte, 1600)
	mask[12] = 255
	img := logoPNG("claude", mask, false)
	if img == "" || logoPNG("bad", mask, false) != "" || logoPNG("pi", mask[:110], false) != "" {
		t.Fatal("invalid art data")
	}
	a := artwork{logos: map[string]*logo{"claudefalse": {id: 17, png: img}}}
	a.place("claude", 3, 4, false)
	a.place("claude", 20, 4, false)
	out := a.render(false)
	if strings.Count(out, "a=t,") != 1 || strings.Count(out, "a=p,") != 2 || !strings.Contains(out, "[5;4H") || !strings.Contains(out, "[5;21H") {
		t.Fatal("sender and receiver placements")
	}
	if !strings.Contains(a.render(false), "d=i,i=17") || !strings.Contains(a.render(true), "d=I,i=17") {
		t.Fatal("stale logo")
	}
}
