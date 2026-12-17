package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
)

var (
	base   = tcell.GetColor("#11151c")
	panel  = tcell.GetColor("#191f29")
	rule   = tcell.GetColor("#303c4a")
	ink    = tcell.GetColor("#e2eaf1")
	muted  = tcell.GetColor("#96a6bb")
	mint   = tcell.GetColor("#71e1bd")
	active = tcell.GetColor("#203d40")
	amber  = tcell.GetColor("#ffca78")
)

func fill(s tcell.Screen, x, y, w, h int, bg tcell.Color) {
	style := tcell.StyleDefault.Background(bg)
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			s.SetContent(i, j, ' ', nil, style)
		}
	}
}

func printAt(s tcell.Screen, x, y, w int, color tcell.Color, text string) {
	if w > 0 {
		tview.Print(s, text, x, y, w, tview.AlignLeft, color)
	}
}

func (u *ui) Draw(s tcell.Screen) {
	w, h := s.Size()
	fill(s, 0, 0, w, h, base)
	s.HideCursor()
	if w < 38 || h < 7 {
		printAt(s, 0, 0, w, amber, "Enlarge to 38 × 7 to view notes")
		return
	}
	if u.mode == showHelp {
		u.help.draw(s, w, h)
		return
	}
	left := 24
	layout := "2006-01-02  15:04:05"
	if w < 64 {
		left, layout = 16, "Jan 02  15:04"
	}
	x := left + 2
	fill(s, 0, 0, w, 1, panel)
	fill(s, 0, 0, 8, 1, mint)
	printAt(s, 0, 0, 8, base, "[::b]  /god")
	path := u.db.dir
	if home, err := os.UserHomeDir(); err == nil && (path == home || strings.HasPrefix(path, home+"/")) {
		path = "~" + strings.TrimPrefix(path, home)
	}
	path = strings.Map(func(r rune) rune {
		if r < 32 {
			return ' '
		}
		return r
	}, path)
	if width := uniseg.StringWidth(path); width > w-11 {
		g := uniseg.NewGraphemes(path)
		for width > w-12 && g.Next() {
			width -= g.Width()
		}
		_, end := g.Positions()
		path = "…" + path[end:]
	}
	printAt(s, 10, 0, w-11, ink, tview.Escape(path))

	for y := 1; y < h-2; y++ {
		s.SetContent(left, y, '│', nil, tcell.StyleDefault.Foreground(rule).Background(base))
	}
	printAt(s, 2, 2, left-2, muted, fmt.Sprintf("[::b]NOTES  %d", len(u.notes)))
	heading, color := "PREVIEW", muted
	if u.creating {
		heading, color = "NEW NOTE", mint
	} else if u.mode == edit || u.mode == confirmLeave {
		heading, color = "EDIT", mint
	}
	printAt(s, x, 2, w-x, color, "[::b]"+heading)

	rows := h - 6
	u.top = max(0, min(u.top, u.index))
	if u.index >= u.top+rows {
		u.top = u.index - rows + 1
	}
	if u.top+rows > len(u.notes) {
		u.top = max(0, len(u.notes)-rows)
	}
	for i := u.top; i < min(len(u.notes), u.top+rows); i++ {
		y := 4 + i - u.top
		color := ink
		if i == u.index && !u.creating {
			fill(s, 0, y, left, 1, active)
			printAt(s, 0, y, 1, mint, "▌")
			color = mint
		}
		printAt(s, 2, y, left-2, color, u.notes[i].Created.Local().Format(layout))
	}
	if len(u.notes) == 0 {
		printAt(s, 2, 4, left-2, muted, "No notes yet")
	}
	if len(u.notes) == 0 && !u.creating {
		printAt(s, x, 4, w-x, mint, "[::b]n[::-]  New note")
	} else {
		u.editor.SetRect(x, 4, w-x-1, rows)
		u.editor.Draw(s)
	}
	if u.message != "" {
		printAt(s, 1, h-2, w-2, amber, tview.Escape(u.message))
	}
	fill(s, 0, h-1, w, 1, panel)
	hint := "n new   j/k move   ↵ edit   d delete   r reload   ? help   q quit"
	if w < 68 {
		hint = "n new  j/k  ↵ edit  d del  ? help"
	}
	switch u.mode {
	case edit:
		hint = "Ctrl+S save    Esc back"
	case confirmDelete:
		hint = "Delete note?    y yes    Esc cancel"
	case confirmLeave:
		hint = "s save    d discard    Esc resume"
	}
	printAt(s, 1, h-1, w-1, mint, hint)
}
