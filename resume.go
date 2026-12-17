package main

import (
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type resumeView struct {
	home, interacted    bool
	openOnly, stepsOnly bool
	query               string
	beforeQuery         string
	beforeSearch        agentKey
	line                *tview.InputField
	beforeReview        scope
}

func (g *agentGroup) target() entry {
	if g.match != nil {
		return *g.match
	}
	if len(g.prompts) > 0 {
		return g.prompts[0]
	}
	return g.latest
}

func (g *agentGroup) step() entry {
	for _, e := range g.notes {
		if e.Next && !e.Complete {
			return e
		}
	}
	return entry{}
}

func hostName(e entry) string {
	h, _ := cfg.host(e.AtPlace.Host)
	if h.Name == "" {
		return e.AtPlace.Host
	}
	return h.Name
}

// Require all words to match the same entry and its context. A project
// match keeps the usual resume action. A text match selects that exact item.
func (d *desk) include(g *agentGroup) bool {
	if _, ok := d.data.live(g.agent); d.openOnly && !ok {
		return false
	}
	if d.stepsOnly && g.step().ID == "" {
		return false
	}
	words := strings.Fields(strings.ToLower(d.query))
	if len(words) == 0 {
		return true
	}
	name := g.agent.groupKey().harness
	common := strings.ToLower(strings.Join([]string{hostName(g.agent), name, agentNames[name]}, " "))
	matches := func(e entry, body bool) bool {
		w := d.data.Work[e.workKey()]
		hay := common + " " + strings.ToLower(strings.Join([]string{e.AtPlace.Dir, w.Project, w.Branch, w.Tree, w.Subject}, " "))
		if body {
			hay += " " + strings.ToLower(e.Text+" "+e.Summary)
		}
		for _, word := range words {
			if !strings.Contains(hay, word) {
				return false
			}
		}
		return true
	}
	if matches(g.agent, false) {
		return true
	}
	for _, rows := range [][]entry{g.prompts, g.notes} {
		for i, e := range rows {
			if g.match != nil && !e.At.After(g.match.At) {
				break
			}
			if matches(e, true) {
				g.match = &rows[i]
				break
			}
		}
	}
	return g.match != nil
}

func (d *desk) goHome() {
	if d.scope >= pruneScope {
		d.scope = d.beforeReview
	}
	d.home = true
	d.focus, d.inList, d.onlyFrom = 0, false, ""
	d.menus, d.path = nil, nil
	d.rebuild()
}

func (d *desk) needsInput(g *agentGroup) bool {
	return d.data.Activity[g.agent.ID] == "needs input"
}

func (d *desk) openHistory() {
	d.home = false
	d.beforeReview = d.scope
	d.focus = len(d.menus)
	d.inList = d.focus > 0
	d.rebuild()
}

func (d *desk) startLine(step bool) {
	caption, text := " /  ", d.query
	if step {
		caption = " Next  "
		d.mode = editStep
		d.draft = d.menus[0].group.step()
		if d.draft.ID == "" {
			d.draft = d.newNote()
			d.draft.Next = true
		}
		text = d.draft.Text
	}
	d.line = tview.NewInputField().SetLabel(caption).SetLabelColor(mint).
		SetFieldBackgroundColor(panel).SetFieldTextColor(ink).SetText(text)
	d.line.SetBackgroundColor(panel)
	if !step {
		d.beforeQuery, d.beforeSearch = d.query, d.rootKey
		d.line.SetChangedFunc(func(value string) {
			d.query = value
			d.rebuild()
		})
	}
	d.line.Focus(nil)
}

func (d *desk) saveStep() bool {
	e := d.draft
	e.Text = strings.TrimSpace(d.line.GetText())
	if e.Text == "" {
		d.status = "Add a next step or press Esc to cancel"
		return false
	}
	if e.ID != "" {
		if !d.change(e) {
			return false
		}
	} else {
		r, err := call(e.AtPlace.Host, request{Op: "add", Entry: e})
		if err != nil {
			d.status = err.Error()
			return false
		}
		d.version++
		e.ID, e.At = r.ID, time.Now()
		d.data.Entries = append([]entry{e}, d.data.Entries...)
	}
	d.status = "Next step saved · c to mark it done"
	return true
}

func (d *desk) lineKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEscape, tcell.KeyCtrlC:
		if d.mode != editStep {
			d.query, d.rootKey = d.beforeQuery, d.beforeSearch
		}
	case tcell.KeyEnter, tcell.KeyCtrlS:
		if d.mode == editStep && !d.saveStep() {
			return
		}
	case tcell.KeyUp, tcell.KeyDown:
		if d.mode != editStep {
			if ev.Key() == tcell.KeyUp {
				d.moveAgent(-1)
			} else {
				d.moveAgent(1)
			}
		}
		return
	default:
		d.line.InputHandler()(ev, nil)
		return
	}
	d.line.Blur()
	d.line = nil
	d.mode = browse
	d.rebuild()
}

// Home acts on conversations. Keep destructive entry operations in history
// where it is clear which exact prompt or note they will affect.
func (d *desk) resumeKey(k tcell.Key, c rune) bool {
	d.interacted = true
	switch {
	case k == tcell.KeyEscape && (d.query != "" || d.openOnly || d.stepsOnly):
		d.query, d.openOnly, d.stepsOnly = "", false, false
		d.rebuild()
	case c == '/':
		d.startLine(false)
	case c == '!':
		for offset := 1; offset <= len(d.agents); offset++ {
			i := (d.agentPos + offset) % len(d.agents)
			if d.needsInput(d.agents[i]) {
				d.moveAgent(i - d.agentPos)
				return true
			}
		}
		d.status = "No agents asking for input in this view"
	case c == 'o':
		d.openOnly = !d.openOnly
		d.rebuild()
	case c == 'f':
		d.stepsOnly = !d.stepsOnly
		d.rebuild()
	case c == ' ':
		d.showOriginal = !d.showOriginal
	case k == tcell.KeyPgUp:
		d.moveAgent(-d.pageLines)
	case k == tcell.KeyPgDn:
		d.moveAgent(d.pageLines)
	case k == tcell.KeyHome:
		d.moveAgent(-len(d.agents))
	case k == tcell.KeyEnd:
		d.moveAgent(len(d.agents))
	case c == 'l' || k == tcell.KeyRight || k == tcell.KeyTab:
		d.openHistory()
	case c == 'N' || c == 'x' || c == 'v' || c == 'm':
		d.openHistory()
		return false
	case c == 'n':
		if len(d.menus) == 0 {
			d.openHistory()
			d.begin(entry{AtPlace: d.here})
		} else {
			d.startLine(true)
		}
	case c == 'c':
		d.status = "n to leave a next step"
		if len(d.menus) > 0 {
			if step := d.menus[0].group.step(); step.ID != "" {
				step.Complete = true
				if d.change(step) {
					d.status = "Step done · saved in Notes"
				}
			}
		}
	case k == tcell.KeyEnter:
		if len(d.menus) > 0 {
			g := d.menus[0].group
			e := g.target()
			if e.Harness == "" && e.Parent == "" && len(g.prompts) > 0 {
				e = g.agent
			}
			d.jump(e, "jump")
		}
	case k == tcell.KeyCtrlC || k == tcell.KeyEscape || k == tcell.KeyUp || k == tcell.KeyDown || c != 0 && strings.ContainsRune("jktpgari?qX", c):
		return false
	case c == 'd' || c == 'e' || c == 's' || c == 'b':
		d.status = "l opens history for individual prompts and notes"
	}
	return true
}
