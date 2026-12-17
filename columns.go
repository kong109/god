package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

var brand = map[string]tcell.Color{
	"codex": tcell.GetColor("#10a37f"), "agy": tcell.GetColor("#3186ff"), "claude": tcell.GetColor("#d97757"),
	"pi": tcell.GetColor("#96bbb5"), "omp": tcell.GetColor("#e05735"), "opencode": tcell.GetColor("#608dff"), "?": amber,
}

func (e entry) route() string {
	if e.Harness == "" {
		return "note"
	}
	sender := e.Sender
	if sender == "" {
		sender = "me"
	} else if sender == "?" {
		sender = "unknown"
	}
	return sender + " → " + e.Harness
}

func (d *desk) mark(s tcell.Screen, x, y int, kind string, dim bool) {
	if d.art.place(kind, x, y, dim) {
		return
	}
	color := brand[kind]
	if dim {
		color = muted
	}
	if kind == "system" {
		printAt(s, x, y, 2, muted, "⚙")
		return
	}
	printAt(s, x, y, 2, color, icons[kind])
}
func (d *desk) rowState(e entry) string {
	if d.scope == legacyScope {
		return "directory"
	}
	if d.data.Missing[e.ID] {
		return "missing directory"
	}
	dest, ok := d.data.live(e)
	if !ok {
		return "closed"
	}
	if d.scope == tabScope && dest.Tab != d.here.Tab && e.AtPlace.Tab == d.here.Tab {
		return "moved"
	}
	return ""
}
func (d *desk) drawColumn(s tcell.Screen, c column, branches map[string]bool, x, width, rows int, focus bool) {
	col := muted
	if focus {
		col = mint
	}
	printAt(s, x+1, 2, width-2, col, fmt.Sprintf("[::b]%s  %d", c.title, len(c.rows)))
	for y := 1; y < rows+4; y++ {
		s.SetContent(x+width-1, y, '│', nil, tcell.StyleDefault.Foreground(rule).Background(base))
	}
	top := max(0, min(c.pos-rows/2, len(c.rows)-rows))
	for i := top; i < min(len(c.rows), top+rows); i++ {
		e := c.rows[i]
		y := 4 + i - top
		color := ink
		if i == c.pos {
			bg := panel
			if focus {
				bg = active
				color = mint
			}
			fill(s, x, y, width-1, 1, bg)
			printAt(s, x, y, 1, col, "▌")
		}
		dim := d.rowState(e) != ""
		if dim {
			color = muted
		}
		status := "○"
		if e.Complete {
			status = "✓"
		}
		printAt(s, x+1, y, 2, color, status)
		d.mark(s, x+3, y, e.Sender, dim)
		stamp := e.At.Local().Format("01/02 15:04:05")
		if width < 23 {
			stamp = e.At.Local().Format("01/02 15:04")
		}
		printAt(s, x+5, y, width-9, color, stamp)
		if branches[e.ID] {
			printAt(s, x+5+len(stamp), y, 1, col, "›")
		}
		if e.Harness == "" {
			printAt(s, x+6+len(stamp), y, 2, color, "✎")
		} else {
			d.mark(s, x+6+len(stamp), y, e.Harness, dim)
		}
	}
	if len(c.rows) == 0 {
		printAt(s, x+1, 4, width-2, muted, "No entries")
	}
}
func (d *desk) Draw(s tcell.Screen) {
	w, h := s.Size()
	s.HideCursor()
	fill(s, 0, 0, w, h, base)
	if w < 40 || h < 9 {
		printAt(s, 0, 0, w, amber, "Enlarge to 40 × 9")
		return
	}
	if d.home && d.mode != showInfo {
		d.drawResume(s, w, h)
		return
	}
	fill(s, 0, 0, w, 1, panel)
	fill(s, 0, 0, 8, 1, mint)
	printAt(s, 0, 0, 8, base, "[::b]  /god")
	filters := "Mine"
	if d.hidden > 0 {
		filters += fmt.Sprintf("   a show %d more", d.hidden)
	}
	if d.all || d.linking != "" || d.scope >= pruneScope {
		filters = "All inputs"
	}
	if d.incoming {
		filters = "Incoming"
	}
	branch := "Conversation"
	if d.onlyFrom != "" || d.scope >= pruneScope && !d.thread {
		branch = "Prompt"
	}
	title := fmt.Sprintf("%s   %s   %s", cfg.Local.Name, filters, branch)
	if d.refreshing {
		title += "   · syncing"
	}
	if d.data.Paused {
		title += "   · paused"
	}
	if len(d.data.Offline) > 0 {
		title += "   · offline " + strings.Join(d.data.Offline, ", ")
	}
	printAt(s, 10, 0, w-11, ink, tview.Escape(title))
	if d.mode == showInfo {
		e := d.current()
		host, _ := cfg.host(e.AtPlace.Host)
		for i, line := range []string{"ENTRY  " + e.At.Local().Format("2006-01-02 15:04:05 MST"), "ID         " + e.ID, "Parent     " + e.Parent, "Host       " + host.Name, "Session    " + e.AtPlace.Session, "Tab        " + e.AtPlace.Tab, "Pane       " + e.AtPlace.Block, "Current    " + e.pane(), "Route      " + e.route(), "Thread     " + e.Thread, "Directory  " + e.AtPlace.Dir, "Press any key to return"} {
			printAt(s, 2, i+1, w-3, ink, tview.Escape(line))
		}
		return
	}
	if d.mode == showHelp {
		help := []string{"HISTORY   Esc return to Resume", "j/k select    l / Enter open    h back", "Prompts / Notes / contacted agents", "t tab    p pane    g global    a all/mine", "b prompt/conversation    v old notes", "n agent note   m annotate   e edit note", "N independent note in invoking pane", "c complete/reopen   s correct sender", "Enter jump or recover    d delete branch", "x missing worktrees    D review bulk prune", "X prune closed · missing dirs + main", "PgUp/PgDn scroll     r refresh     q quit", "Ctrl+S save    Esc cancel    i details", "Gray entries are closed, moved or missing.", "Space  See details / Codex summary", "Press any key to return"}
		for i, line := range help {
			printAt(s, 2, i+1, w-3, ink, line)
		}
		return
	}
	if d.scope < pruneScope {
		d.drawFeed(s, w, h)
	} else {
		d.drawHistory(s, w, h)
	}
	e := d.current()
	if e.ID != "" {
		host, _ := cfg.host(e.AtPlace.Host)
		extra := e.route() + "   " + host.Name + "  " + e.AtPlace.Dir
		if d.scope == pruneScope {
			if d.data.canPrune(e.ID) {
				extra = "Eligible · " + extra
			} else {
				extra = "Review separately · " + extra
			}
		}
		printAt(s, 1, h-3, w-2, muted, tview.Escape(extra))
	}
	hint := "j/k move  h/l branch  n note  m attach  c complete  Enter jump  ? help  q quit"
	if w < 80 {
		hint = "j/k move  h/l branch  n note  ? help"
	}
	sub := "t tab  p pane  g global  a all/mine  b branch  v notes  x missing  X prune all"
	if e.Summary != "" {
		label := "See details"
		if d.showOriginal {
			label = "Show summary"
		}
		hint = "Space " + label + "   j/k move   h/l branch   m attach   c complete   ? help"
	}
	if d.scope < pruneScope {
		sub = "Esc resume list   t tab   p pane   g all hosts   a all inputs"
		hint = "j/k agents   l open   n agent note   ? help   q quit"
		if d.focus > 0 {
			hint = "j/k select   l open   h back   n note   ? help"
		}
		if d.inList {
			hint = "j/k move   Enter jump   h back   m attach   ? help"
		}
		if e.Summary != "" {
			label := "Space details"
			if d.showOriginal {
				label = "Space summary"
			}
			hint = label + "   " + hint
		}
	}
	if d.scope == legacyScope {
		hint = "n copy to tab   m attach to prior selection   t back"
		sub = "Original directory notebook · /god directory to edit"
	}
	if d.linking != "" {
		hint = "Choose parent · Enter link   Esc cancel"
	}
	switch d.mode {
	case edit:
		hint = "Ctrl+S save    Esc back"
		sub = ""
	case confirmLeave:
		hint = "s save   d discard   Esc resume"
	case confirmRecovery:
		hint = "y resume exact thread   f fresh shell   Esc cancel"
		if _, err := resumeCommand(d.draft); err != nil {
			hint = "f fresh shell   Esc keep"
			sub = err.Error()
		}
	case confirmDelete:
		if d.closed != nil {
			sub = d.closed.summary()
			hint = "Prune these entries?  y yes  Esc cancel"
			break
		}
		names := []string{}
		notes := 0
		for _, v := range d.pending {
			p, _ := cfg.host(v.AtPlace.Host)
			if !slices.Contains(names, p.Name) {
				names = append(names, p.Name)
			}
			if v.Harness == "" {
				notes++
			}
		}
		sub = fmt.Sprintf("%d prompts · %d notes · %s", len(d.pending)-notes, notes, strings.Join(names, ", "))
		hint = "Delete these entries?   y yes   Esc keep"
	case correctSender:
		hint = "m me   u unknown   p link parent   Esc cancel"
	}
	if d.status != "" {
		sub = d.status
	}
	printAt(s, 1, h-2, w-2, amber, tview.Escape(sub))
	fill(s, 0, h-1, w, 1, panel)
	printAt(s, 1, h-1, w-1, mint, hint)
}

func (d *desk) drawHistory(s tcell.Screen, w, h int) {
	width := 23
	if w < 64 {
		width = 20
	}
	visible := max(1, (w-22)/width)
	level := max(0, len(d.path)-1)
	start := max(0, min(level, len(d.cols)-visible))
	end := min(len(d.cols), start+visible)
	branches := d.branches()
	for i := start; i < end; i++ {
		d.drawColumn(s, d.cols[i], branches, (i-start)*width, width, h-7, i == level)
	}
	x := (end-start)*width + 1
	if start > 0 {
		printAt(s, 1, 1, width-2, muted, fmt.Sprintf("← %d levels", start))
	}
	e := d.current()
	heading := "PREVIEW"
	if d.mode == edit || d.mode == confirmLeave {
		heading = "EDIT NOTE"
	} else if e.ID != "" {
		heading = "ACTIVE"
		if e.Complete {
			heading = "COMPLETE"
		}
		if state := d.rowState(e); state != "" {
			heading += " · " + state
		}
		if e.Harness != "" {
			heading += " · " + e.route()
		}
	}
	if d.mode == browse && e.Harness != "" {
		switch {
		case e.Summary != "" && d.showOriginal:
			heading = "ORIGINAL · " + heading
		case e.Summary != "":
			heading = "SUMMARY · " + heading
		case e.SummaryState == "pending":
			heading += " · summarizing"
		case e.SummaryState == "failed":
			heading += " · original (summary unavailable)"
		}
	}
	printAt(s, x, 2, w-x-1, mint, "[::b]"+heading)
	if e.ID == "" && d.mode == browse {
		printAt(s, x, 4, w-x, muted, "n  Write a note")
	} else {
		d.editor.SetRect(x, 4, w-x-1, h-7)
		d.editor.Draw(s)
	}
}
