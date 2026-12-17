package main

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
)

func age(at time.Time) string {
	since := time.Since(at)
	switch {
	case since < time.Minute:
		return "now"
	case since < time.Hour:
		return fmt.Sprintf("%dm", int(since.Minutes()))
	case since < 24*time.Hour:
		return fmt.Sprintf("%dh", int(since.Hours()))
	case since < 7*24*time.Hour:
		return fmt.Sprintf("%dd", int(since.Hours()/24))
	}
	return at.Local().Format("Jan 2")
}

func plain(text string) string {
	// The home view shows a handful of lines. Do not wrap megabytes of
	// pasted input on every keystroke. Search and history keep the full text.
	text = strings.TrimSpace(text)
	if len(text) > 8192 {
		end := 8192
		for !utf8.RuneStart(text[end]) {
			end--
		}
		text = text[:end] + "…"
	}
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

func clip(text string, width int) string {
	if width <= 0 {
		return ""
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	if uniseg.StringWidth(text) <= width {
		return text
	}
	g := uniseg.NewGraphemes(text)
	end := 0
	for g.Next() {
		width -= g.Width()
		if width < 1 {
			break
		}
		_, end = g.Positions()
	}
	return text[:end] + "…"
}

func label(s tcell.Screen, x, y, width int, color tcell.Color, bold bool, value string) {
	text := tview.Escape(clip(value, width))
	if bold {
		text = "[::b]" + text
	}
	printAt(s, x, y, width, color, text)
}

func (d *desk) work(e entry) workspace {
	w := d.data.Work[e.workKey()]
	if w.Project == "" {
		w.Project = e.project()
	}
	return w
}

func (d *desk) state(e entry) (string, tcell.Color) {
	if reason := d.rowState(e); reason != "" {
		return reason, muted
	}
	state := d.data.Activity[e.ID]
	switch state {
	case "":
		return "open", muted
	case "working":
		return state, mint
	case "idle":
		return state, muted
	}
	return state, amber
}

func (d *desk) topic(g *agentGroup) string {
	if g.match != nil {
		return d.excerpt(*g.match)
	}
	if step := g.step(); step.ID != "" {
		return "→ " + step.Text
	}
	// Keep a recognizable topic beside a very short follow-up like "yes".
	for _, p := range g.prompts {
		if text := d.displayText(p); len(strings.TrimSpace(text)) >= 12 {
			return text
		}
	}
	return d.displayText(g.latest)
}

// If a summary omitted the matched word, show a short excerpt of the source.
func (d *desk) excerpt(e entry) string {
	text := d.displayText(e)
	if d.query == "" {
		return text
	}
	for _, word := range strings.Fields(strings.ToLower(d.query)) {
		for _, src := range []string{text, e.Text, e.Summary} {
			lower := strings.ToLower(src)
			i := strings.Index(lower, word)
			if i < 0 {
				continue
			}
			offset := len([]rune(lower[:i]))
			if offset <= 22 {
				return src
			}
			return "…" + string([]rune(src)[offset-14:])
		}
	}
	return text
}

func (d *desk) resumeList(s tcell.Screen, width, h int) {
	fit := max(1, (h-4)/4)
	d.pageLines = fit
	top := max(0, min(d.agentPos-fit/2, len(d.agents)-fit))
	label(s, 2, 1, width-4, muted, true, fmt.Sprintf("RECENT    %d / %d", d.agentPos+1, len(d.agents)))
	for y := 1; y < h-2; y++ {
		s.SetContent(width-1, y, '│', nil, tcell.StyleDefault.Foreground(rule).Background(base))
	}
	for i := top; i < min(top+fit, len(d.agents)); i++ {
		g := d.agents[i]
		e := g.agent
		name := e.groupKey().harness
		y := 3 + 4*(i-top)
		color, sub := ink, ink
		if i == d.agentPos {
			fill(s, 0, y, width-1, 3, active)
			for line := y; line < y+3; line++ {
				printAt(s, 0, line, 1, mint, "▌")
			}
			color = mint
		}
		dim := d.rowState(e) != ""
		if dim {
			color, sub = muted, muted
		}
		if name == "" {
			printAt(s, 2, y, 2, muted, "✎")
		} else {
			d.mark(s, 2, y, name, dim)
		}
		w := d.work(e)
		title := w.Project
		if w.Tree != "" {
			title += " / " + w.Tree
		}
		when := age(g.latest.At)
		at := width - 3 - len(when)
		label(s, 5, y, at-6, color, true, title)
		printAt(s, at, y, len(when), muted, when)
		label(s, 2, y+1, width-5, sub, false, plain(d.topic(g)))
		state, tint := d.state(e)
		if state == "missing directory" {
			state = "missing"
		}
		start := width - 3 - len(state)
		meta := agentNames[name] + " · " + hostName(e)
		if e.pane() == d.here.Block && e.AtPlace.Host == d.here.Host && state != "pane reused" {
			meta = agentNames[name] + " · here"
		}
		label(s, 2, y+2, start-3, muted, false, meta)
		label(s, start, y+2, len(state), tint, false, state)
	}
}

func paragraph(s tcell.Screen, x, y, width, rows int, value string) int {
	if rows <= 0 {
		return y
	}
	lines := tview.WordWrap(tview.Escape(plain(value)), width)
	for i, line := range lines[:min(len(lines), rows)] {
		if i == rows-1 && len(lines) > rows {
			printAt(s, x, y, width-1, ink, line)
			printAt(s, x+width-1, y, 1, muted, "…")
		} else {
			printAt(s, x, y, width, ink, line)
		}
		y++
	}
	return y
}

func (d *desk) resumeDetail(s tcell.Screen, x, width, h int) {
	g := d.menus[0].group
	p := g.target()
	w := d.work(p)
	name := g.agent.groupKey().harness
	state, tint := d.state(g.agent)
	title := w.Project
	if w.Tree != "" {
		title += " / " + w.Tree
	}
	title += "  ·  " + agentNames[name]
	y, end := 2, h-2
	if h < 14 {
		y = 1
	}
	if name != "" {
		d.mark(s, x, y, name, d.rowState(g.agent) != "")
	}
	label(s, x+3, y, width-len(state)-5, ink, true, title)
	label(s, x+width-len(state), y, len(state), tint, true, state)
	y++
	where := hostName(p)
	if w.Branch != "" {
		where += "  ·  " + w.Branch
	}
	if w.Tree != "" {
		where += "  ·  worktree"
	}
	if h >= 15 {
		label(s, x, y, width, muted, false, where)
		y++
		if h >= 19 {
			label(s, x, y, width, muted, false, p.AtPlace.Dir)
			y++
		}
		y++
	}
	step := g.step()
	if step.ID != "" && step.ID != p.ID && end-y >= 5 {
		label(s, x, y, width, amber, true, "NEXT STEP    n edit   c done")
		y = paragraph(s, x, y+1, width, min(3, end-y-4), step.Text) + 1
	}
	heading := "LAST REQUEST"
	if p.Harness == "" {
		heading = "NOTE"
	}
	text := d.displayText(p)
	if g.match != nil {
		heading = "MATCHING REQUEST"
		if p.Harness == "" {
			heading = "MATCHING NOTE"
		}
		text = d.excerpt(p)
	}
	if p.Sender != "" {
		heading += " · " + p.route()
	}
	if p.Complete {
		heading += " · complete"
	}
	format := "Mon 15:04"
	if time.Since(p.At) > 6*24*time.Hour {
		format = "Jan 2 15:04"
	}
	heading += "   " + p.At.Local().Format(format)
	if p.Summary != "" && text == p.Summary {
		heading += "  ·  summary"
	}
	label(s, x, y, width, mint, true, heading)
	y = paragraph(s, x, y+1, width, min(end-y-1, 6, max(2, (end-y)/2)), text) + 1
	for _, n := range g.notes {
		if n.Next || n.ID == p.ID {
			continue
		}
		if end-y >= 3 {
			label(s, x, y, width, muted, true, "LAST NOTE   "+age(n.At))
			y = paragraph(s, x, y+1, width, min(2, end-y-1), n.Text) + 1
		}
		break
	}
	if w.Subject != "" && end-y >= 2 {
		label(s, x, y, width, muted, true, "LATEST COMMIT   "+age(time.Unix(w.CommitTime, 0)))
		y = paragraph(s, x, y+1, width, min(2, end-y-1), w.Subject) + 1
	}
	if end-y >= 2 && len(g.prompts) > 0 {
		shown := 0
		for _, e := range g.prompts {
			if e.ID == p.ID {
				continue
			}
			if shown == 0 {
				section := "BEFORE THAT"
				if g.match != nil || p.Harness == "" {
					section = "RECENT REQUESTS"
				}
				label(s, x, y, width, muted, true, section)
				y++
			}
			label(s, x, y, 6, muted, false, age(e.At))
			label(s, x+7, y, width-7, ink, false, plain(d.displayText(e)))
			y++
			shown++
			if y >= end || shown >= 5 {
				break
			}
		}
	}
}

func (d *desk) drawResume(s tcell.Screen, w, h int) {
	fill(s, 0, 0, w, 1, panel)
	fill(s, 0, 0, 8, 1, mint)
	printAt(s, 0, 0, 8, base, "[::b]  /god")
	filters := []string{"This tab", "This pane", "All hosts"}[d.scope]
	if d.all {
		filters += " · All inputs"
	} else if d.incoming {
		filters += " · Incoming"
	} else {
		filters += " · Mine"
	}
	if d.openOnly {
		filters += " · Open"
	}
	if d.stepsOnly {
		filters += " · Next steps"
	}
	if d.query != "" {
		filters += " · /" + d.query
	}
	if w < 68 && len(d.agents) > 0 {
		filters = fmt.Sprintf("%d/%d  %s", d.agentPos+1, len(d.agents), filters)
	}
	notice, color := "", muted
	waiting, steps := 0, 0
	for _, g := range d.agents {
		if d.needsInput(g) {
			waiting++
		}
		if g.step().ID != "" {
			steps++
		}
	}
	if steps > 0 && !d.stepsOnly {
		notice = fmt.Sprintf("f  Next steps  %d", steps)
	}
	if waiting > 0 {
		notice, color = fmt.Sprintf("!  Needs input  %d", waiting), amber
	}
	if d.refreshing {
		notice = "Syncing"
	}
	if d.data.Paused {
		notice, color = "Capture paused", amber
	}
	if len(d.data.Offline) > 0 {
		notice, color = "Offline · "+strings.Join(d.data.Offline, ", "), amber
	}
	size := min(w/3, uniseg.StringWidth(notice))
	label(s, 10, 0, w-12-size, ink, true, "Resume    "+filters)
	label(s, w-size-1, 0, size, color, false, notice)
	fill(s, 0, h-1, w, 1, panel)
	if d.mode == showHelp {
		help := []string{
			"RESUME",
			"j/k   Choose a conversation     Enter   Open in Rex",
			"l     Browse prompts, notes and contacted agents",
			"Esc   Return here from history or clear filters",
			"/     Find a project, branch, agent, prompt or note",
			"n     Leave or edit a next step    c   Finish the step",
			"N     Independent note here        m   Annotate request",
			"Space Switch summaries and originals   i   Entry details",
			"",
			"FILTERS",
			"t   This tab    p   This pane    g   All hosts",
			"a   Include agent inputs    o   Open panes only",
			"f   Next steps only    !   Next waiting agent    r   Refresh",
			"",
			"x   Missing folders    X   Review closed panes for pruning",
			"v   Old directory notes    q   Quit",
		}
		for i, line := range help[:min(len(help), h-2)] {
			shade := ink
			if i == 0 || line == "FILTERS" {
				shade = mint
			}
			label(s, 2, i+1, w-4, shade, shade == mint, line)
		}
		printAt(s, 2, h-1, w-3, mint, "Press any key to return")
		return
	}
	d.pageLines = 1
	if len(d.agents) == 0 {
		title, hint := "No conversations yet", "Send a prompt in Rex or press n to write a note here."
		switch {
		case d.query != "" || d.openOnly || d.stepsOnly:
			title, hint = "No matches", "Esc clears filters"
		case d.scope == paneScope:
			title, hint = "No captured prompts in this pane", "New agent sessions load hooks. N saves a note here."
		case d.scope != globalScope:
			title, hint = "Nothing here yet", "g shows conversations across all hosts"
		case d.hidden > 0:
			title, hint = "No personal requests yet", "a includes agent inputs"
		case d.refreshing:
			title, hint = "Checking your hosts…", ""
		}
		label(s, 3, h/2-1, w-5, ink, true, title)
		paragraph(s, 3, h/2+1, w-5, 2, hint)
	} else {
		x := 2
		if w >= 68 && h >= 12 {
			left := min(52, w*42/100)
			d.resumeList(s, left, h)
			x = left + 2
		}
		d.resumeDetail(s, x, w-x-2, h)
	}
	d.resumeFooter(s, w, h)
}

func (d *desk) resumeFooter(s tcell.Screen, w, h int) {
	action := "resume"
	sub := ""
	if len(d.menus) > 0 {
		m := d.menus[0]
		count := func(n int, unit string) string {
			if n != 1 {
				unit += "s"
			}
			return fmt.Sprintf("%d %s", n, unit)
		}
		sub = count(len(m.group.prompts), "prompt") + " · " + count(len(m.group.notes), "note")
		if len(m.contacts) > 0 {
			sub += " · " + count(len(m.contacts), "agent") + " contacted"
		}
		if d.showOriginal {
			sub += "     Space summaries"
		} else if m.group.target().Summary != "" {
			sub += "     Space original"
		}
		if m.group.match != nil {
			action = "jump"
		}
		if _, ok := d.data.live(m.group.agent); !ok {
			action = "recover"
		}
		if d.data.Missing[m.group.agent.ID] {
			action = "check"
		}
		if d.data.Activity[m.group.agent.ID] == "pane reused" {
			action = "open pane"
		}
	}
	hint := "j/k choose   Enter " + action + "   / search   l history   n next step   ? help"
	if w >= 81 {
		hint += "   q quit"
	}
	if len(hint) > w-2 {
		hint = "j/k  Enter " + action + "  / find  l history  n next  ?"
	}
	if len(hint) > w-2 {
		hint = "j/k  Enter  / find  l history  n  ?"
	}
	if d.query != "" || d.openOnly || d.stepsOnly {
		sub = "Esc clear filters   " + sub
	}
	shade := muted
	switch d.mode {
	case confirmDelete:
		sub, shade = d.closed.summary(), amber
		hint = "Prune these entries?   y yes   Esc keep"
	case confirmRecovery:
		sub, shade = "Pane closed · reopen the saved conversation?", amber
		hint = "y resume thread   f fresh shell   Esc cancel"
		if _, err := resumeCommand(d.draft); err != nil {
			sub, hint = err.Error(), "f fresh shell   Esc cancel"
		}
	}
	if d.line != nil {
		hint = "Type to filter   ↑/↓ select   Enter apply   Esc cancel"
		if d.mode == editStep {
			hint = "Enter save   Esc cancel"
		}
		d.line.SetRect(0, h-2, w, 1)
		d.line.Draw(s)
		if d.status != "" {
			hint = d.status
		}
	} else {
		if d.status != "" {
			sub, shade = d.status, amber
		}
		label(s, 1, h-2, w-2, shade, false, sub)
	}
	printAt(s, 1, h-1, w-2, mint, tview.Escape(hint))
}
