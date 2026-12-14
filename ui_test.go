package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestNoteWorkflow(t *testing.T) {
	db := testStore(t, t.TempDir(), t.TempDir())
	u, err := newUI(db)
	if err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(80, 24)
	u.Draw(screen)
	press := func(key tcell.Key, ch rune) {
		ev := tcell.NewEventKey(key, ch, tcell.ModNone)
		if forward := u.key(ev); forward != nil {
			u.InputHandler()(forward, nil)
		}
		u.Draw(screen)
	}
	typeText := func(s string) {
		for _, ch := range s {
			press(tcell.KeyRune, ch)
		}
	}
	check := func(m mode, count int, want string) {
		t.Helper()
		if u.mode != m || len(u.notes) != count || u.editor.GetText() != want {
			t.Fatalf("mode %v, %d notes, %q (%s)", u.mode, len(u.notes), u.editor.GetText(), u.message)
		}
	}

	typeText("n")
	press(tcell.KeyCtrlS, 0)
	check(edit, 0, "")
	typeText("jkqd")
	press(tcell.KeyEnter, 0)
	u.PasteHandler()("a paste", nil)
	press(tcell.KeyCtrlS, 0)
	check(browse, 1, "jkqd\na paste")
	typeText("nnext")
	press(tcell.KeyCtrlS, 0)
	check(browse, 2, "next")
	typeText("j")
	check(browse, 2, "jkqd\na paste")
	typeText("k")
	press(tcell.KeyEnter, 0)
	typeText("!")
	press(tcell.KeyEscape, 0)
	check(confirmLeave, 2, "next!")
	typeText("d")
	check(browse, 2, "next")
	typeText("e?")
	press(tcell.KeyCtrlS, 0)
	check(browse, 2, "next?")
	typeText("d")
	check(confirmDelete, 2, "next?")
	press(tcell.KeyEscape, 0)
	check(browse, 2, "next?")
	typeText("dy")
	check(browse, 1, "jkqd\na paste")
	typeText("dy")
	check(browse, 0, "")
	if got, err := db.load(); err != nil || len(got) != 0 {
		t.Fatalf("deleted notes: %v, %v", got, err)
	}
}

func TestPagePreview(t *testing.T) {
	db := testStore(t, t.TempDir(), t.TempDir())
	text := strings.Repeat("line\n", 50)
	if _, err := db.change(note{}, &text); err != nil {
		t.Fatal(err)
	}
	u, err := newUI(db)
	if err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(60, 12)
	u.Draw(screen)
	forward := u.key(tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModNone))
	if forward == nil {
		t.Fatal("page down ignored")
	}
	u.InputHandler()(forward, nil)
	u.Draw(screen)
	if offset, _ := u.editor.GetOffset(); offset == 0 || u.editor.GetText() != text || u.mode != browse {
		t.Fatal("preview did not scroll in place")
	}
}
