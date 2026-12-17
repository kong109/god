package main

import (
	"path/filepath"
	"slices"
	"strings"
)

// A conversation can move to another pane. Fall back to the pane only for
// harnesses which don't supply a conversation ID.
type agentKey struct {
	host, harness, thread, block string
}

type agentGroup struct {
	agent, latest  entry
	prompts, notes []entry
	match          *entry
}

func (e entry) groupKey() agentKey {
	k := agentKey{host: e.AtPlace.Host, harness: e.Harness, thread: e.Thread}
	if k.harness == "" {
		k.harness = e.NoteAgent
	}
	if k.thread == "" {
		k.block = e.pane()
	}
	return k
}
func (e entry) project() string {
	dir := strings.ReplaceAll(e.AtPlace.Dir, `\`, "/")
	if dir == "" {
		return "—"
	}
	return filepath.Base(dir)
}

func noteOwner(e entry, byID map[string]entry) entry {
	for depth := 0; e.Harness == "" && e.Parent != "" && depth < len(byID); depth++ {
		parent, ok := byID[e.Parent]
		if !ok {
			break
		}
		e = parent
	}
	return e
}

const (
	promptsItem = iota
	notesItem
	firstContact
)

type agentMenu struct {
	group    *agentGroup
	contacts []*agentGroup
	pos      int
}

func (m agentMenu) child() *agentGroup {
	i := m.pos - firstContact
	if i < 0 || i >= len(m.contacts) {
		return nil
	}
	return m.contacts[i]
}

func (g *agentGroup) add(e entry) {
	if g.latest.ID == "" {
		g.latest = e
	}
	if e.Harness == "" {
		g.notes = append(g.notes, e)
	} else {
		if len(g.prompts) == 0 {
			g.agent = e
		}
		g.prompts = append(g.prompts, e)
	}
}

func (g *agentGroup) initial() int {
	if len(g.prompts) == 0 {
		return notesItem
	}
	return promptsItem
}

// Build a graph from the recorded parent IDs. The root list observes the
// scope and sender filters. Delegations may cross tabs and hosts.
func (d *desk) conversations(roots []entry) {
	byID := make(map[string]entry, len(d.data.Entries))
	for _, e := range d.data.Entries {
		byID[e.ID] = e
	}
	groups := map[agentKey]*agentGroup{}
	for _, e := range d.data.Entries {
		owner := noteOwner(e, byID)
		key := owner.groupKey()
		if groups[key] == nil {
			groups[key] = &agentGroup{agent: owner}
		}
		groups[key].add(e)
	}
	d.agents = nil
	d.agentPos = 0
	scoped := map[agentKey]*agentGroup{}
	for _, e := range roots {
		owner := noteOwner(e, byID)
		key := owner.groupKey()
		if scoped[key] == nil {
			scoped[key] = &agentGroup{agent: owner}
			d.agents = append(d.agents, scoped[key])
		}
		scoped[key].add(e)
	}

	if d.home {
		d.agents = slices.DeleteFunc(d.agents, func(g *agentGroup) bool { return !d.include(g) })
		d.menus = nil
	}
	for i, g := range d.agents {
		if g.agent.groupKey() == d.rootKey {
			d.agentPos = i
			break
		}
	}
	old := d.menus
	d.menus = nil
	if len(d.agents) == 0 {
		d.focus = 0
		d.inList = false
		return
	}
	d.rootKey = d.agents[d.agentPos].agent.groupKey()
	visited := map[agentKey]bool{}
	for g := d.agents[d.agentPos]; g != nil; {
		key := g.agent.groupKey()
		visited[key] = true
		m := agentMenu{group: g, pos: g.initial()}
		if g.match != nil && g.match.Harness == "" {
			m.pos = notesItem
		}
		seen := map[agentKey]bool{}
		for _, e := range d.data.Entries {
			if e.Parent == "" || e.Harness == "" {
				continue
			}
			parent, ok := byID[e.Parent]
			if !ok || parent.groupKey() != key {
				continue
			}
			if d.onlyFrom != "" && parent.groupKey() == d.onlyAgent && parent.ID != d.onlyFrom {
				continue
			}
			child := e.groupKey()
			if !visited[child] && !seen[child] {
				m.contacts = append(m.contacts, groups[child])
				seen[child] = true
			}
		}
		level := len(d.menus)
		if level < len(old) && old[level].group.agent.groupKey() == key {
			prev := old[level]
			if child := prev.child(); child != nil {
				i := slices.IndexFunc(m.contacts, func(g *agentGroup) bool { return g.agent.groupKey() == child.agent.groupKey() })
				if i >= 0 {
					m.pos = firstContact + i
				}
			} else {
				m.pos = prev.pos
			}
		}
		d.menus = append(d.menus, m)
		g = m.child()
	}
	d.focus = min(d.focus, len(d.menus))
}

func (d *desk) entryList() []entry {
	if len(d.menus) == 0 {
		return nil
	}
	m := d.menus[len(d.menus)-1]
	if m.pos == notesItem {
		return m.group.notes
	}
	return m.group.prompts
}

// The focused agent can have a deeper contact selected. Recover the row
// under the cursor, even when the content pane shows another conversation.
func (d *desk) closedAgent() (entry, bool) {
	if d.inList || d.linking != "" || d.focus >= len(d.menus) {
		return entry{}, false
	}
	e := d.menus[d.focus].group.agent
	return e, d.rowState(e) == "closed"
}

func (d *desk) moveAgent(n int) {
	if len(d.agents) == 0 {
		return
	}
	idx := max(0, min(len(d.agents)-1, d.agentPos+n))
	if idx == d.agentPos {
		return
	}
	d.rootKey = d.agents[idx].agent.groupKey()
	d.onlyFrom = ""
	d.menus = nil
	d.path = nil
	d.rebuild()
}

func (d *desk) moveMenu(n int) {
	if d.focus == 0 {
		d.moveAgent(n)
		return
	}
	m := &d.menus[d.focus-1]
	pos := max(0, min(firstContact+len(m.contacts)-1, m.pos+n))
	if pos == m.pos {
		return
	}
	m.pos = pos
	d.menus = d.menus[:d.focus]
	d.path = nil
	d.rebuild()
}

func (d *desk) right() {
	if d.focus < len(d.menus) {
		d.focus++
	} else if len(d.menus) > 0 {
		d.inList = true
	}
}

func (d *desk) left() {
	if d.inList {
		d.inList = false
	} else if d.focus > 0 {
		d.focus--
	}
}

func (d *desk) newNote() entry {
	if len(d.menus) == 0 {
		return entry{AtPlace: d.here}
	}
	g := d.menus[len(d.menus)-1].group
	e := g.agent
	return entry{AtPlace: e.AtPlace, Current: e.Current, NoteAgent: e.groupKey().harness, Thread: e.Thread}
}
