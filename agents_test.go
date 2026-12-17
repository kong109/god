package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestConversationMenuDepthAndNotes(t *testing.T) {
	p := fixture("codex", "primary", "p", "")
	c := fixture("claude", "review", "c", p.ID)
	c.Sender = "codex"
	g := fixture("agy", "worker", "g", c.ID)
	g.Sender = "claude"
	again := fixture("codex", "primary", "return", g.ID)
	again.Sender = "agy"
	d := desk{here: p.AtPlace, editor: tview.NewTextArea(), data: snapshot{Entries: []entry{again, g, c, p}}}
	d.rebuild()
	press := func(keys string) {
		for _, key := range keys {
			d.key(tcell.NewEventKey(tcell.KeyRune, key, 0))
		}
	}
	press("ljjljj")
	if len(d.menus) != 3 || len(d.menus[2].contacts) != 0 || d.current().ID != "g" {
		t.Fatal("failed to expand contacts or stop the cycle")
	}
	press("ljn")
	if d.mode != edit || d.draft.Parent != "" || d.draft.Thread != "worker" || d.draft.NoteAgent != "agy" {
		t.Fatal("agent note must belong to the selected conversation")
	}
	n := d.draft
	n.Text, n.ID = "A note", "note"
	d.back()
	d.data.Entries = append([]entry{n}, d.data.Entries...)
	d.rebuild()
	if len(d.agents) != 1 || d.current().ID != n.ID || len(d.menus) != 3 {
		t.Fatal("a delegated note changed the root conversation or folded the tree")
	}
	press("klm")
	if d.draft.Parent != "g" {
		t.Fatal("annotation not tied to the exact prompt")
	}
	d.back()
	j := journal{Entries: []entry{n, g, p}}
	resumed := g
	resumed.ID, resumed.AtPlace.Block = "resumed", "block:replacement"
	j.receive(resumed, "")
	if j.find(n.ID).pane() != resumed.pane() {
		t.Fatal("note did not follow the resumed agent")
	}
	j.applyIgnore(g.actor().Key, true, nil)
	if j.find(n.ID) != nil {
		t.Fatal("ignoring an agent should remove its notes")
	}
}

func TestConversationIdentityAndSelection(t *testing.T) {
	e := fixture("codex", "one", "id", "")
	second := fixture("codex", "two", "other", "")
	remote := e
	remote.ID, remote.AtPlace.Host = "remote", "other"
	older := e
	older.ID, older.AtPlace.Block = "older", "block:old"
	d := desk{scope: globalScope, editor: tview.NewTextArea(), data: snapshot{Entries: []entry{e, second, remote, older}}}
	d.rebuild()
	if len(d.agents) != 3 || len(d.entryList()) != 2 {
		t.Fatal("identity must include host and thread")
	}
	d.right()
	d.right()
	d.move(1)
	if d.current().ID != "older" {
		t.Fatal("select exact older prompt")
	}
	d.data.Entries = slices.Insert(d.data.Entries, 0, fixture("pi", "arrived", "fresh", ""))
	d.rebuild()
	if d.agentPos != 1 || d.current().ID != "older" || !d.inList {
		t.Fatal("refresh changed selection")
	}
}

func TestConversationFeed(t *testing.T) {
	a := fixture("codex", "chat", "first", "")
	a.Summary = "First summary"
	a.Text = strings.Repeat("long original\n", 45) + "last line"
	b := fixture("codex", "chat", "second", "")
	b.Summary = "Second summary"
	d := desk{here: a.AtPlace, editor: tview.NewTextArea(), data: snapshot{Entries: []entry{a, b}}}
	d.rebuild()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	render := func(w, h int) string {
		screen.SetSize(w, h)
		d.Draw(screen)
		var out strings.Builder
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, _, _, _ := screen.GetContent(x, y)
				out.WriteRune(r)
			}
			out.WriteByte('\n')
		}
		return out.String()
	}
	view := render(100, 24)
	for _, text := range []string{"AGENTS", "Prompts", "Notes", "First summary", "Second summary"} {
		if !strings.Contains(view, text) {
			t.Fatal("missing " + text)
		}
	}
	d.key(tcell.NewEventKey(tcell.KeyRune, ' ', 0))
	render(70, 14)
	d.key(tcell.NewEventKey(tcell.KeyPgDn, 0, 0))
	if d.scroll == 0 {
		t.Fatal("long prompts should scroll")
	}
	d.right()
	d.right()
	d.move(1)
	if d.scroll != 0 || !strings.Contains(render(80, 22), b.Text) {
		t.Fatal("next item should start at the top in original mode")
	}
	render(40, 9)
}
