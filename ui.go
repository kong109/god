package main

import (
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type mode int

const (
	browse mode = iota
	edit
	confirmDelete
	confirmLeave
)

type ui struct {
	help helpView
	*tview.Box
	app                *tview.Application
	db                 store
	editor             *tview.TextArea
	notes              []note
	index, top         int
	mode               mode
	creating, quitting bool
	message            string
}

func newUI(db store) (*ui, error) {
	notes, err := db.load()
	if err != nil {
		return nil, err
	}
	u := &ui{Box: tview.NewBox(), app: tview.NewApplication(), db: db, notes: notes,
		editor: tview.NewTextArea().SetTextStyle(tcell.StyleDefault.Foreground(ink).Background(base)).
			SetPlaceholder("Start typing…").SetPlaceholderStyle(tcell.StyleDefault.Foreground(muted).Background(base))}
	u.editor.SetBackgroundColor(base)
	u.app.SetRoot(u, true).EnablePaste(true).SetInputCapture(u.key)
	u.selectNote(0)
	return u, nil
}

func (u *ui) selectNote(i int) {
	u.mode, u.creating, u.quitting = browse, false, false
	u.index = max(0, min(i, len(u.notes)-1))
	u.editor.Blur()
	u.editor.SetText(u.current().Text, false)
}

func (u *ui) current() note {
	if u.creating || len(u.notes) == 0 {
		return note{}
	}
	return u.notes[u.index]
}

func (u *ui) begin(create bool) {
	u.creating, u.mode = create, edit
	u.editor.SetText(u.current().Text, true)
	u.editor.Focus(nil)
}

func (u *ui) save() {
	text := u.editor.GetText()
	if strings.TrimSpace(text) == "" {
		u.message = "Write something before saving."
		return
	}
	original := u.current()
	notes, err := u.db.change(original, &text)
	if err != nil {
		u.message = err.Error()
		return
	}
	u.notes = notes
	index := 0
	if !u.creating {
		index = slices.IndexFunc(notes, func(n note) bool { return n.Created.Equal(original.Created) })
	}
	u.selectNote(index)
	u.message = "Saved"
}

func (u *ui) remove() {
	u.mode = browse
	notes, err := u.db.change(u.current(), nil)
	if err != nil {
		u.message = err.Error()
		return
	}
	u.notes = notes
	u.selectNote(u.index)
	u.message = "Deleted"
}

// The application filters commands before forwarding editor keys here.
func (u *ui) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return u.editor.InputHandler()
}

func (u *ui) PasteHandler() func(string, func(tview.Primitive)) {
	if u.mode != edit {
		return nil
	}
	return u.editor.PasteHandler()
}

func (u *ui) key(ev *tcell.EventKey) *tcell.EventKey {
	u.message = ""
	key, ch := ev.Key(), ev.Rune()
	if key != tcell.KeyRune {
		ch = 0
	}
	switch u.mode {
	case confirmDelete:
		if ch == 'y' {
			u.remove()
		} else {
			u.mode = browse
		}
	case confirmLeave:
		quit := u.quitting
		u.mode, u.quitting = edit, false
		switch {
		case ch == 's' || key == tcell.KeyCtrlS:
			u.save()
		case ch == 'd':
			u.selectNote(u.index)
		}
		if quit && u.mode == browse {
			u.app.Stop()
		}
	case edit:
		switch key {
		case tcell.KeyCtrlS:
			u.save()
		case tcell.KeyEscape, tcell.KeyCtrlC:
			if u.editor.GetText() != u.current().Text {
				u.mode, u.quitting = confirmLeave, key == tcell.KeyCtrlC
			} else if key == tcell.KeyCtrlC {
				u.app.Stop()
			} else {
				u.selectNote(u.index)
			}
		default:
			return ev
		}
	case showHelp:
		u.mode = u.help.key(key, ch)
	case browse:
		switch {
		case ch == '?':
			u.help = helpView{section: helpNotebook}
			u.mode = showHelp
		case ch == 'q' || key == tcell.KeyCtrlC || key == tcell.KeyEscape:
			u.app.Stop()
		case ch == 'n' || ch == 'a' || key == tcell.KeyCtrlN:
			u.begin(true)
		case len(u.notes) > 0 && (key == tcell.KeyPgUp || key == tcell.KeyPgDn || key == tcell.KeyCtrlF || key == tcell.KeyCtrlB):
			return ev
		case ch == 'j' || key == tcell.KeyDown:
			u.selectNote(u.index + 1)
		case ch == 'k' || key == tcell.KeyUp:
			u.selectNote(u.index - 1)
		case ch == 'e' || ch == 'i' || key == tcell.KeyEnter:
			u.begin(len(u.notes) == 0)
		case ch == 'd' && len(u.notes) > 0:
			u.mode = confirmDelete
		case ch == 'r':
			notes, err := u.db.load()
			if err != nil {
				u.message = err.Error()
				break
			}
			u.notes = notes
			u.selectNote(0)
			u.message = "Reloaded"
		}
	}
	return nil
}
