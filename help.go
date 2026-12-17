package main

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type shortcut struct{ key, action string }
type helpSection struct {
	name string
	keys []shortcut
}

const (
	helpResume = iota
	helpHistory
	helpCleanup
	helpOld
	helpNotebook
)

var filters = []shortcut{
	{"", "VIEWS AND TOOLS"},
	{"p / t / g", "Invoking pane, this tab or all hosts"},
	{"a", "Switch between personal and all inputs"},
	{"Space / i", "Switch original and summary, or show entry details"},
	{"x / X", "Review missing folders or closed panes. X then a includes all"},
	{"v / r / q", "Browse old notes, refresh or quit"},
}

var helpSections = []helpSection{
	{"Resume", append([]shortcut{
		{"", "PICK UP WHERE YOU LEFT OFF"},
		{"j / k", "Choose a conversation. ↓/↑ also work"},
		{"Enter", "Open or recover a pane, or jump to a search match"},
		{"l / →", "Open the conversation in History"},
		{"/", "Search work and text. Enter applies the filter"},
		{"Esc", "Clear filters or quit if none are set"},
		{"PgUp/PgDn", "Move a page through conversations"},
		{"o / f", "Filter to open panes or unfinished steps"},
		{"!", "Find the next agent waiting for input"},
		{"", "NOTES"},
		{"n", "Write or edit the next step. Enter saves"},
		{"c", "Finish the step and keep it in Notes"},
		{"N / m", "Write a standalone note or annotate the selection"},
	}, filters...)},
	{"History", append([]shortcut{
		{"", "FOLLOW A CONVERSATION"},
		{"Esc", "Return directly to Resume"},
		{"j / k", "Select a conversation, menu item or entry"},
		{"h / l", "Move a column back or forward with h/l or ←/→"},
		{"Tab", "Advance a column and wrap to the first"},
		{"Enter", "Recover a closed agent, advance a column or jump to an entry"},
		{"PgUp/PgDn", "Scroll through long text"},
		{"b", "Limit contacted agents to the selected prompt"},
		{"", "ENTRIES"},
		{"n / N", "Add a conversation note or a standalone note"},
		{"m / e", "Annotate the selection or edit a note"},
		{"Ctrl+S", "Save a note. Esc goes back"},
		{"c / s", "Toggle completion or correct a prompt’s sender"},
		{"d", "Review deletion of this entry and its children"},
	}, filters...)},
	{"Cleanup", []shortcut{
		{"", "REVIEW HISTORY"},
		{"x", "Show entries with a missing directory"},
		{"j / k", "Choose an entry"},
		{"h / l", "Move up or down the tree"},
		{"b", "Switch between prompt and conversation branches"},
		{"i", "Show entry details"},
		{"d", "Review deletion of one eligible branch"},
		{"D", "Review all eligible missing branches"},
		{"X", "Review closed panes on all hosts. Keep worktrees by default"},
		{"a", "In the X review, include all closed panes or restore defaults"},
		{"y", "Confirm the reviewed deletion"},
		{"Esc", "Cancel the review or return to Resume"},
		{"r / q", "Refresh or quit"},
		{"", "Closed panes with missing folders clear automatically on refresh."},
		{"", "Only dashboard history is removed."},
	}},
	{"Old notes", []shortcut{
		{"", "DIRECTORY NOTES"},
		{"j / k", "Select a note"},
		{"PgUp/PgDn", "Scroll through long text"},
		{"n", "Copy a note into this tab"},
		{"m", "Attach a copy to the previous selection"},
		{"Ctrl+S", "Save the copy"},
		{"Esc", "Cancel editing or return to Resume"},
		{"q", "Quit"},
		{"", "Use /god directory to edit the originals."},
	}},
	{"Directory", []shortcut{
		{"", "DIRECTORY NOTEBOOK"},
		{"j / k", "Select a note"},
		{"PgUp/PgDn", "Scroll through long text"},
		{"n", "Add a note"},
		{"Enter / e", "Edit the selected note"},
		{"Ctrl+S", "Save a note"},
		{"Esc", "Leave the editor or quit"},
		{"d", "Review deletion of this note"},
		{"r / q", "Reload or quit"},
	}},
}

// Help has its own cursor. Changing sections never moves the underlying view.
type helpView struct{ section, top, limit, page int }

func (d *desk) currentHelp() helpView {
	switch {
	case d.home:
		return helpView{section: helpResume}
	case d.scope == pruneScope:
		return helpView{section: helpCleanup}
	case d.scope == legacyScope:
		return helpView{section: helpOld}
	default:
		return helpView{section: helpHistory}
	}
}

func (v *helpView) key(k tcell.Key, c rune) mode {
	switch {
	case c == 'j' || k == tcell.KeyDown:
		v.top++
	case c == 'k' || k == tcell.KeyUp:
		v.top--
	case k == tcell.KeyPgDn || k == tcell.KeyCtrlF:
		v.top += v.page
	case k == tcell.KeyPgUp || k == tcell.KeyCtrlB:
		v.top -= v.page
	case k == tcell.KeyHome:
		v.top = 0
	case k == tcell.KeyEnd:
		v.top = v.limit
	case c == 'l' || c == 'h' || k == tcell.KeyTab || k == tcell.KeyBacktab || k == tcell.KeyRight || k == tcell.KeyLeft:
		if v.section != helpNotebook {
			step := 1
			if c == 'h' || k == tcell.KeyBacktab || k == tcell.KeyLeft {
				step = -1
			}
			v.section = (v.section + step + helpNotebook) % helpNotebook
			v.top = 0
		}
	default:
		return browse
	}
	v.top = max(0, min(v.top, v.limit))
	return showHelp
}

func (v *helpView) draw(s tcell.Screen, w, h int) {
	fill(s, 0, 0, w, 1, panel)
	fill(s, 0, 0, 8, 1, mint)
	printAt(s, 0, 0, 8, base, "[::b]  /god")
	printAt(s, 10, 0, w-11, ink, "[::b]Keyboard shortcuts")
	section := helpSections[v.section]
	if v.section == helpNotebook || w < 49 {
		label(s, 2, 1, w-4, mint, true, section.name)
	} else {
		x := 1
		for i, item := range helpSections[:helpNotebook] {
			color := muted
			if i == v.section {
				fill(s, x, 1, len(item.name)+2, 1, active)
				color = mint
			}
			label(s, x+1, 1, len(item.name), color, i == v.section, item.name)
			x += len(item.name) + 4
		}
	}
	lines := make([]shortcut, 0, len(section.keys))
	for _, row := range section.keys {
		width := w - 16
		if row.key == "" {
			width = w - 4
		}
		for _, part := range tview.WordWrap(row.action, width) {
			lines = append(lines, shortcut{row.key, part})
			if row.key != "" {
				row.key = " "
			}
		}
	}
	first := 3
	if h < 12 {
		first = 2
	}
	v.page = h - 1 - first
	v.limit = max(0, len(lines)-v.page)
	v.top = min(v.top, v.limit)
	for i, row := range lines[v.top:min(len(lines), v.top+v.page)] {
		y := first + i
		if row.key == "" {
			label(s, 2, y, w-4, muted, true, row.action)
		} else {
			label(s, 2, y, 11, mint, true, row.key)
			label(s, 14, y, w-16, ink, false, row.action)
		}
	}
	hint := "Tab section   Esc close"
	if v.section == helpNotebook {
		hint = "Esc close"
	}
	if v.limit > 0 {
		hint = "j/k scroll   " + hint
		pos := fmt.Sprintf("%d–%d/%d", v.top+1, v.top+v.page, len(lines))
		printAt(s, w-len(pos)-1, 0, len(pos), muted, pos)
	}
	fill(s, 0, h-1, w, 1, panel)
	printAt(s, 1, h-1, w-2, mint, hint)
}
