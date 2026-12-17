package main

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

var agentNames = map[string]string{"codex": "Codex", "claude": "Claude", "pi": "Pi", "omp": "OMP", "agy": "AGY", "opencode": "OpenCode", "": "Notes"}

func divider(s tcell.Screen, x, h int) {
	for y := 1; y < h-3; y++ {
		s.SetContent(x, y, '│', nil, tcell.StyleDefault.Foreground(rule).Background(base))
	}
}

func (d *desk) drawAgent(s tcell.Screen, g *agentGroup, x, y, w int, selected, focused bool) {
	e := g.agent
	name := e.groupKey().harness
	dim := d.rowState(e) != ""
	fg := ink
	if selected {
		bg := panel
		if focused {
			bg = active
			fg = mint
		}
		fill(s, x, y, w-1, 2, bg)
		printAt(s, x, y, 1, mint, "▌")
	}
	if dim {
		fg = muted
	}
	if name == "" {
		printAt(s, x+1, y, 2, fg, "✎")
	} else {
		d.mark(s, x+1, y, name, dim)
	}
	label := agentNames[name] + " · " + e.project()
	printAt(s, x+4, y, w-5, fg, tview.Escape(label))
	id := e.Thread
	if id == "" {
		id = e.pane()
	}
	if len(id) > 5 {
		id = id[len(id)-5:]
	}
	format := "01/02 15:04"
	if w < 20 {
		format = "15:04"
	}
	meta := g.latest.At.Local().Format(format) + " " + id
	if d.scope == globalScope && w >= 21 {
		host, _ := cfg.host(e.AtPlace.Host)
		meta = g.latest.At.Local().Format("15:04") + " " + host.Name + " " + id
	}
	printAt(s, x+2, y+1, w-3, muted, tview.Escape(meta))
}

func (d *desk) drawAgents(s tcell.Screen, width, h int) {
	focused := !d.inList && d.focus == 0
	color := muted
	if focused {
		color = mint
	}
	scope := []string{"TAB", "PANE", "GLOBAL"}[d.scope]
	printAt(s, 1, 2, width-2, color, fmt.Sprintf("[::b]AGENTS %d · %s", len(d.agents), scope))
	divider(s, width-1, h)
	if len(d.agents) == 0 {
		printAt(s, 1, 4, width-2, muted, "No agents")
		return
	}
	fit := max(1, (h-7)/2)
	top := max(0, min(d.agentPos-fit/2, len(d.agents)-fit))
	for i := top; i < min(len(d.agents), top+fit); i++ {
		d.drawAgent(s, d.agents[i], 0, 4+(i-top)*2, width, i == d.agentPos, focused)
	}
}

func (d *desk) drawMenu(s tcell.Screen, level, x, w, h int) {
	m := d.menus[level]
	focused := !d.inList && d.focus == level+1
	color := muted
	if focused {
		color = mint
	}
	header := agentNames[m.group.agent.groupKey().harness]
	if level > 0 {
		header = fmt.Sprintf("› %s · %d", header, level+1)
	}
	printAt(s, x+1, 2, w-2, color, "[::b]"+tview.Escape(header))
	divider(s, x+w-1, h)
	for i, label := range []string{"Prompts", "Notes"} {
		y := 4 + i
		count := len(m.group.prompts)
		if i == notesItem {
			count = len(m.group.notes)
		}
		fg := ink
		if i == m.pos {
			bg := panel
			if focused {
				bg = active
				fg = mint
			}
			fill(s, x, y, w-1, 1, bg)
			printAt(s, x, y, 1, mint, "▌")
		}
		num := fmt.Sprint(count)
		printAt(s, x+1, y, w-len(num)-3, fg, label)
		printAt(s, x+w-2-len(num), y, len(num), fg, num)
	}
	if len(m.contacts) == 0 {
		return
	}
	if h < 13 {
		if child := m.child(); child != nil {
			printAt(s, x+1, 5, w-2, color, "› "+agentNames[child.agent.groupKey().harness])
		}
		return
	}
	printAt(s, x+1, 7, w-2, muted, fmt.Sprintf("CONTACTED %d", len(m.contacts)))
	fit := (h - 11) / 2
	pos := m.pos - firstContact
	top := max(0, min(pos-fit/2, len(m.contacts)-fit))
	for i := top; i < min(len(m.contacts), top+fit); i++ {
		d.drawAgent(s, m.contacts[i], x, 8+(i-top)*2, w, i == pos, focused)
	}
}

// Keep the root agent list pinned. When a chain is deeper than the screen,
// slide the middle columns to follow the focused tier.
func (d *desk) drawFeed(s tcell.Screen, w, h int) {
	left := min(32, max(12, w/4+2))
	menuWidth := min(22, max(11, w/5))
	d.drawAgents(s, left, h)
	fit := max(1, (w-left-26)/menuWidth)
	start := min(max(0, len(d.menus)-fit), max(0, d.focus-1))
	x := left
	for i := start; i < min(start+fit, len(d.menus)); i++ {
		d.drawMenu(s, i, x, menuWidth, h)
		x += menuWidth
	}
	x++
	width := w - x - 1
	if d.mode == edit || d.mode == confirmLeave {
		printAt(s, x, 2, width, mint, "[::b]EDIT NOTE")
		d.editor.SetRect(x, 4, width, h-7)
		d.editor.Draw(s)
		return
	}
	header := "PROMPTS"
	if len(d.menus) > 0 && d.menus[len(d.menus)-1].pos == notesItem {
		header = "NOTES"
	}
	if len(d.path) == 0 {
		printAt(s, x, 2, width, mint, "[::b]"+header)
		printAt(s, x, 4, width, muted, "No entries · n to write a note")
		return
	}
	c := d.cols[len(d.path)-1]
	focus := muted
	if d.inList {
		focus = mint
	}
	mode := "summaries"
	if d.showOriginal {
		mode = "originals"
	}
	title := fmt.Sprintf("%s  %d/%d", header, c.pos+1, len(c.rows))
	if header == "PROMPTS" && width >= len(title)+len(mode)+6 {
		title += "   ·  " + mode
	}
	printAt(s, x, 2, width, focus, "[::b]"+title)
	branches := d.branches()
	// Wrap only the selected entry and its visible neighbours. Keep the
	// selected timestamp in view when paging through a long original.
	lines := func(i int) []string {
		text := strings.ReplaceAll(d.displayText(c.rows[i]), "\t", "    ")
		return tview.WordWrap(tview.Escape(text), width-3)
	}
	current := lines(c.pos)
	d.pageLines = max(1, h-8)
	d.scrollMax = max(0, len(current)-d.pageLines)
	d.scroll = min(d.scroll, d.scrollMax)
	current = current[d.scroll:]
	y := 4
	top := c.pos
	visible := map[int][]string{c.pos: current}
	// Fit preceding entries above the selection without hiding its body.
	for top > 0 {
		before := lines(top - 1)
		if y+len(before)+2+len(current)+1 > h-3 {
			break
		}
		top--
		visible[top] = before
		y += len(before) + 2
	}
	y = 4
	for i := top; i < len(c.rows) && y < h-4; i++ {
		e := c.rows[i]
		body, ok := visible[i]
		if !ok {
			body = lines(i)
		}
		selected := i == c.pos
		fg := ink
		state := d.rowState(e)
		if state != "" {
			fg = muted
		}
		if selected {
			bg := panel
			if d.inList {
				bg = active
			}
			fill(s, x, y, width, min(1+len(body), h-3-y), bg)
			printAt(s, x, y, 1, mint, "▌")
		}
		status := "○"
		if e.Complete {
			status = "✓"
		}
		color := muted
		if selected {
			color = mint
		}
		printAt(s, x+1, y, 1, color, status)
		d.mark(s, x+3, y, e.Sender, state != "")
		stamp := e.At.Local().Format("01/02 15:04:05")
		if width < 38 {
			stamp = e.At.Local().Format("15:04")
		}
		printAt(s, x+5, y, len(stamp), color, stamp)
		iconX := x + 6 + len(stamp)
		if e.Harness == "" {
			printAt(s, iconX, y, 2, color, "✎")
		} else {
			d.mark(s, iconX, y, e.Harness, state != "")
		}
		meta := e.route()
		if e.Next {
			meta = "next step"
		}
		if e.Harness == "" && e.Parent != "" {
			meta = "annotation"
		}
		if branches[e.ID] {
			meta = "›  " + meta
		}
		if state != "" {
			if state == "missing directory" {
				state = "missing dir"
			}
			if len(meta)+len(state)+4 > width-len(stamp)-9 {
				meta = state
			} else {
				meta += " · " + state
			}
		}
		if len(meta) > width-len(stamp)-9 && state == "" {
			meta = agentNames[e.Harness]
			if branches[e.ID] {
				meta = "› " + meta
			}
		}
		if selected && d.scrollMax > 0 {
			meta = fmt.Sprintf("↕ %d/%d  ", d.scroll+1, d.scrollMax+1) + meta
		}
		printAt(s, iconX+3, y, x+width-iconX-3, color, meta)
		y++
		for _, line := range body {
			if y >= h-3 {
				return
			}
			printAt(s, x+2, y, width-3, fg, line)
			y++
		}
		y++
	}
}
