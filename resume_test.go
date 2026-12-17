package main

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
)

func homeView(entries ...entry) *desk {
	d := &desk{editor: tview.NewTextArea(), scope: globalScope, data: snapshot{Entries: entries}, resumeView: resumeView{home: true}}
	d.rebuild()
	return d
}
func typeKeys(d *desk, keys string) {
	for _, r := range keys {
		d.key(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
}
func special(d *desk, key tcell.Key) { d.key(tcell.NewEventKey(key, 0, 0)) }

func TestResumeSearchAndHistory(t *testing.T) {
	p := fixture("codex", "one", "p", "")
	p.Text = "continue"
	p.AtPlace.Dir = "/src/web"
	old := p
	old.ID, old.Text, old.Summary = "old", "The archive page should support searching by keyboard", "Improve the archive"
	old.At = time.Now().Add(-time.Hour)
	p.At = time.Now()
	worker := fixture("pi", "w", "worker", old.ID)
	worker.Sender = "codex"
	n := entry{ID: "a", Text: "Reproduce with Safari", AtPlace: p.AtPlace, Parent: old.ID}
	other := fixture("codex", "two", "other", "")
	other.AtPlace.Host = "second"
	other.AtPlace.Dir = `C:\projects\web`
	d := homeView(other, worker, p, n, old)
	d.data.Work = map[string]workspace{p.workKey(): {Project: "docs", Tree: "go-web", Branch: "fix-archive"}}
	if len(d.agents) != 2 || d.current().ID != "other" || d.topic(d.agents[1]) != old.Summary {
		t.Fatal("recency, sender or topic")
	}
	typeKeys(d, "/docs")
	special(d, tcell.KeyEscape)
	if d.current().ID != other.ID {
		t.Fatal("cancelled search lost previous position")
	}
	typeKeys(d, "/DOCS codex keyboard")
	special(d, tcell.KeyEnter)
	if len(d.agents) != 1 || d.current().ID != "old" || !strings.Contains(d.topic(d.agents[0]), "keyboard") {
		t.Fatal("missing source match", d.query)
	}
	typeKeys(d, "l")
	if d.home || !d.inList || d.current().ID != "old" || len(d.entryList()) != 2 {
		t.Fatal("must land on the exact older prompt")
	}
	typeKeys(d, " hjj")
	if d.current().ID != "worker" || len(d.menus) != 2 {
		t.Fatal("lost contacted agent")
	}
	special(d, tcell.KeyEscape)
	if !d.home || d.current().ID != "old" || !d.showOriginal {
		t.Fatal("must restore search and preview mode")
	}
	special(d, tcell.KeyEscape)
	if d.query != "" || len(d.agents) != 2 || d.current().ID != "p" {
		t.Fatal("must preserve conversation on clear")
	}
	typeKeys(d, "/")
	d.PasteHandler()("fix-archive\n SAFARI", nil)
	special(d, tcell.KeyEnter)
	typeKeys(d, "l")
	if d.current().ID != n.ID || d.menus[0].pos != notesItem {
		t.Fatal("matched annotation missing")
	}
	special(d, tcell.KeyEscape)
	special(d, tcell.KeyEscape)
	typeKeys(d, "/second web")
	special(d, tcell.KeyEnter)
	if d.current().ID != other.ID || d.menus[0].group.match != nil {
		t.Fatal("host search should resume pane")
	}
}

func TestResumeFiltersAndRefresh(t *testing.T) {
	a, b := fixture("agy", "a", "a", ""), fixture("pi", "b", "b", "")
	b.AtPlace.Block = "block:b"
	d := homeView(a, b)
	d.data.Live = map[string]location{b.pane(): b.AtPlace}
	d.data.Activity = map[string]string{"b": "needs input"}
	typeKeys(d, "!")
	if d.current().ID != "b" {
		t.Fatal("waiting agent")
	}
	d.data.Entries = append([]entry{fixture("claude", "new", "new", "")}, d.data.Entries...)
	d.rebuild()
	if d.current().ID != "b" || d.agentPos != 2 {
		t.Fatal("refresh stole selection")
	}
	typeKeys(d, "o")
	if len(d.agents) != 1 || d.current().ID != "b" {
		t.Fatal("open filter")
	}
	typeKeys(d, "f")
	if len(d.agents) != 0 {
		t.Fatal("no steps")
	}
	special(d, tcell.KeyEscape)
	d.data.Missing = map[string]bool{"a": true}
	typeKeys(d, "k")
	special(d, tcell.KeyEnter)
	if d.mode != browse || len(d.pending) != 0 || !strings.Contains(d.status, "missing") {
		t.Fatal("a missing folder must never start deletion on Resume")
	}
	special(d, tcell.KeyHome)
	special(d, tcell.KeyEnter)
	if d.mode != confirmRecovery {
		t.Fatal("recovery requires confirmation")
	}
	special(d, tcell.KeyEscape)
	typeKeys(d, "x")
	if d.scope != pruneScope || d.home {
		t.Fatal("missing folders view")
	}
	special(d, tcell.KeyEscape)
	if d.scope != globalScope || !d.home {
		t.Fatal("restore recent work")
	}
}

func TestStepSurvivesRefreshEditAndCompletion(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	saved := cfg
	cfg = settings{Local: peer{ID: "home", Name: "mac"}}
	t.Cleanup(func() { cfg = saved })
	p := fixture("codex", "one", "p", "")
	if err := updateBook(func(j *journal) error { j.Entries = []entry{p}; return nil }); err != nil {
		t.Fatal(err)
	}
	d := homeView(p)
	typeKeys(d, "nCheck the UI")
	special(d, tcell.KeyEnter)
	j, err := loadBook()
	if err != nil || len(j.Entries) != 2 {
		t.Fatal(err, d.status)
	}
	step := j.Entries[1]
	if !step.Next || step.Complete || step.NoteAgent != p.Harness || step.Thread != p.Thread || step.Parent != "" || step.Text != "Check the UI" {
		t.Fatal("step ownership", step)
	}
	later := p
	later.ID = "later"
	d = homeView(later, step, p)
	typeKeys(d, "f")
	if d.current().ID != "later" || d.menus[0].group.step() != step {
		t.Fatal("lost step after new prompt")
	}
	typeKeys(d, "n cancel")
	special(d, tcell.KeyEscape)
	typeKeys(d, "n again")
	special(d, tcell.KeyEnter)
	typeKeys(d, "c")
	if len(d.agents) != 0 {
		t.Fatal("completed step in filtered view")
	}
	j, err = loadBook()
	if err != nil || len(j.Entries) != 2 || !j.Entries[1].Complete || j.Entries[1].Text != "Check the UI again" || j.Entries[0] != p {
		t.Fatal("expected just the one edited step to be done", err, j.Entries)
	}
}

func TestProgramStatusIsOnlyAHint(t *testing.T) {
	e := fixture("claude", "thread", "id", "")
	e.At = time.Now()
	r := programRecord{State: "done", Effective: "claude-code", Updated: e.At}
	if r.activity(e) != "idle" {
		t.Fatal("done means idle")
	}
	r.State = "blocked"
	if r.activity(e) != "needs input" {
		t.Fatal("waiting status")
	}
	r.ID = "child"
	if r.activity(e) != "" {
		t.Fatal("child state leaked")
	}
	r.ID = ""
	r.Updated = e.At.Add(-time.Minute)
	if r.activity(e) != "" {
		t.Fatal("stale state")
	}
	r.Updated = e.At
	r.Effective = "codex"
	if r.activity(e) != "" {
		t.Fatal("another harness")
	}
}

func TestResumeLayout(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	p := fixture("codex", "a", "p", "")
	p.Text = strings.Repeat("原文 👋 ", 50)
	p.Summary = "Update [red] dashboard"
	p.AtPlace.Dir = "/tmp/project"
	step := entry{AtPlace: p.AtPlace, NoteAgent: p.Harness, Thread: p.Thread, ID: "n", Next: true, Text: "Verify layout"}
	d := homeView(step, p)
	d.data.Live = map[string]location{p.pane(): p.AtPlace}
	for _, size := range [][2]int{{40, 9}, {68, 12}, {80, 24}, {130, 38}} {
		w, h := size[0], size[1]
		s.SetSize(w, h)
		d.Draw(s)
		var out strings.Builder
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, _, _, _ := s.GetContent(x, y)
				out.WriteRune(r)
			}
			out.WriteByte('\n')
		}
		for _, want := range []string{"Resume", "Enter", "Verify layout", "LAST REQUEST", "Update [red] dashboard"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v: missing %s\n%s", size, want, out.String())
			}
		}
	}
	if uniseg.StringWidth(clip("a🏳️‍🌈世界", 4)) > 4 {
		t.Fatal("wide glyph clipped incorrectly")
	}
}
