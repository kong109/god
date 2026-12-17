package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type scope int

const (
	tabScope scope = iota
	paneScope
	globalScope
	pruneScope
	legacyScope
)

type column struct {
	title string
	rows  []entry
	pos   int
}

func (c column) selected() entry {
	if len(c.rows) == 0 {
		return entry{}
	}
	return c.rows[c.pos]
}

type desk struct {
	*tview.Box
	resumeView
	help                         helpView
	art                          *artwork
	app                          *tview.Application
	editor                       *tview.TextArea
	here                         location
	hereAgent                    string
	version                      int
	showOriginal                 bool
	gathered, incoming           bool
	legacyPath                   []string
	legacyScopeFrom              scope
	data                         snapshot
	scope                        scope
	all, thread                  bool
	hidden                       int
	path                         []string
	cols                         []column
	agents                       []*agentGroup
	menus                        []agentMenu
	focus                        int
	onlyFrom                     string
	onlyAgent                    agentKey
	agentPos                     int
	rootKey                      agentKey
	inList                       bool
	scroll, scrollMax, pageLines int
	scrollID                     string
	mode                         mode
	draft                        entry
	pending                      []entry
	closed                       *closedReview
	linking                      string
	status                       string
	refreshing                   bool
	legacy                       []entry
	old                          store
}

const (
	confirmRecovery mode = 10 + iota
	correctSender
	showHelp
	showInfo
	editStep
)

func dashboard() error {
	here, err := origin(actualBlock())
	if err != nil {
		return err
	}
	if dir := os.Getenv("GOD_DIR"); dir != "" {
		here.Dir = dir
	}
	d := &desk{Box: tview.NewBox(), app: tview.NewApplication(), here: here}
	d.home, d.scope = true, globalScope
	if d.art = loadArtwork(); d.art != nil {
		d.app.SetAfterDrawFunc(d.art.paint)
		defer func() { fmt.Fprint(os.Stdout, d.art.render(true)) }()
	}
	d.editor = tview.NewTextArea().SetTextStyle(tcell.StyleDefault.Foreground(ink).Background(base)).SetPlaceholder("Write a note…")
	d.editor.SetBackgroundColor(base)
	d.data, err = snapshotHere()
	if err != nil {
		return err
	}
	slices.Reverse(d.data.Entries)
	d.old, err = openStore(rootDir(), here.Dir)
	if err == nil {
		d.loadLegacy()
	}
	d.rebuild()
	d.app.SetRoot(d, true).EnablePaste(true).SetInputCapture(d.key)
	block := os.Getenv("REX_BLOCK")
	floating := os.Getenv("GOD_ORIGIN") != ""
	if floating {
		defer os.Remove(originFile(block))
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		var last, history, restored, probe time.Time
		modified := func(path string) time.Time {
			if st, err := os.Stat(path); err == nil {
				return st.ModTime()
			}
			return time.Time{}
		}
		defer ticker.Stop()
		for {
			stamp := modified(filepath.Join(rootDir(), "history.json"))
			wake := modified(originFile(block))
			if !wake.Equal(restored) {
				d.app.QueueUpdateDraw(func() {
					if d.mode == browse {
						d.syncInvokingPane()
						restored = wake
						last = time.Time{}
					}
				})
			}
			if time.Since(probe) >= time.Second && (!stamp.Equal(history) || time.Since(last) > 30*time.Second) {
				probe = time.Now()
				if !floating || !minimized(block) {
					d.app.QueueUpdateDraw(func() {
						if d.mode == browse && !d.refreshing {
							last, history = time.Now(), stamp
							d.refresh()
						}
					})
				} else {
					last, history = time.Now(), stamp
				}
			}
			select {
			case <-done:
				return
			case <-ticker.C:
			}
		}
	}()
	return d.app.Run()
}
func (d *desk) loadLegacy() {
	notes, err := d.old.load()
	if err != nil {
		d.status = err.Error()
		return
	}
	d.legacy = nil
	for _, n := range notes {
		d.legacy = append(d.legacy, entry{ID: digest(d.old.dir + n.Created.String()), Text: n.Text, At: n.Created, AtPlace: location{Dir: d.old.dir, Host: d.here.Host}})
	}
}

// Restoring a floating dashboard can change the invoking pane without
// changing the tab. Apply that change before a keystroke can target the old
// selection, even if the previous cross-host refresh is still in flight.
func (d *desk) syncInvokingPane() {
	if os.Getenv("GOD_ORIGIN") == "" {
		return
	}
	id := actualBlock()
	if id == "" || id == d.here.Block {
		return
	}
	loc := d.here
	loc.Block, loc.Dir = id, ""
	proc, _ := foreground(id)
	d.setOrigin(loc, proc)
}

func (d *desk) setOrigin(loc location, proc foregroundProcess) {
	if filepath.IsAbs(proc.Cwd) {
		loc.Dir = proc.Cwd
	}
	if loc.Dir != d.here.Dir {
		d.legacy = nil
		d.old = store{}
		if loc.Dir != "" {
			if st, err := openStore(rootDir(), loc.Dir); err == nil {
				d.old = st
				d.loadLegacy()
			}
		}
	}
	if loc.Block != d.here.Block && d.scope == paneScope {
		d.menus, d.path = nil, nil
		d.focus, d.inList, d.onlyFrom = 0, false, ""
		d.rootKey = agentKey{}
	}
	d.here = loc
	d.hereAgent = harnessName(proc.Name)
	d.rebuild()
}

func (d *desk) refresh() {
	if d.refreshing {
		return
	}
	d.refreshing = true
	version := d.version
	go func() {
		orig := actualBlock()
		loc, locErr := origin(orig)
		if locErr == nil {
			var proc foregroundProcess
			if os.Getenv("GOD_ORIGIN") != "" {
				proc, _ = foreground(orig)
			}
			d.app.QueueUpdateDraw(func() {
				if d.mode == browse && orig == actualBlock() {
					d.setOrigin(loc, proc)
				}
			})
		}
		data, cleanup, err := dashboardOverview()
		d.app.QueueUpdateDraw(func() {
			d.refreshing = false
			if err != nil {
				d.status = err.Error()
				return
			}
			if version != d.version && d.mode == browse {
				d.refresh()
				return
			}
			if d.mode != browse {
				return
			}
			// The first local snapshot arrives before the other hosts. Start on
			// the newest conversation unless the user already picked one.
			if d.home && !d.gathered && !d.interacted {
				d.rootKey = agentKey{}
			}
			d.gathered = true
			d.data = data
			if cleanup != "" {
				d.status = cleanup
			}
			d.rebuild()
		})
	}()
}
func (d *desk) roots() []entry {
	d.incoming = false
	d.hidden = 0
	if d.scope == legacyScope {
		return d.legacy
	}
	var all, mine []entry
	for _, e := range d.data.Entries {
		switch d.scope {
		case tabScope:
			if e.AtPlace.Host != d.here.Host || e.AtPlace.Tab != d.here.Tab {
				continue
			}
		case paneScope:
			if e.AtPlace.Host != d.here.Host || e.pane() != d.here.Block {
				continue
			}
		case pruneScope:
			if !d.data.Missing[e.ID] {
				continue
			}
		}
		all = append(all, e)
	}
	if d.all || d.scope == pruneScope || d.linking != "" {
		return all
	}
	// Ownership follows the conversation across tabs, panes and notes.
	// History is newest first. A later unmarked follow-up cannot promote a
	// worker, and a later handoff cannot demote a personal conversation.
	byID := make(map[string]entry, len(d.data.Entries))
	delegated := map[agentKey]bool{}
	for _, e := range d.data.Entries {
		byID[e.ID] = e
		if e.Harness != "" {
			key := e.groupKey()
			if _, seen := delegated[key]; !seen || e.Sender != "system" {
				delegated[key] = e.Sender != "" || e.Parent != ""
			}
		}
	}
	for _, e := range all {
		owner := noteOwner(e, byID)
		if owner.Sender != "" || owner.Parent != "" || delegated[owner.groupKey()] {
			continue
		}
		mine = append(mine, e)
	}
	d.incoming = d.scope == paneScope && len(mine) == 0 && len(all) > 0
	if d.incoming {
		return all
	}
	d.hidden = len(all) - len(mine)
	return mine
}

// Mark rows with descendants even before the user selects a branch.
func (d *desk) branches() map[string]bool {
	ids := map[string]bool{}
	for _, e := range d.data.Entries {
		if e.Parent != "" {
			ids[e.Parent] = true
		}
	}
	if d.thread {
		threads := map[actor]bool{}
		for _, e := range d.data.Entries {
			if ids[e.ID] && e.Thread != "" {
				threads[e.actor()] = true
			}
		}
		for _, e := range d.data.Entries {
			if e.Thread != "" && threads[e.actor()] {
				ids[e.ID] = true
			}
		}
	}
	return ids
}

func (d *desk) children(e entry) []entry {
	parents := map[string]bool{e.ID: true}
	if d.thread && e.Thread != "" {
		for _, p := range d.data.Entries {
			if p.sameThread(e) {
				parents[p.ID] = true
			}
		}
	}
	var rows []entry
	for _, v := range d.data.Entries {
		if parents[v.Parent] && !slices.Contains(d.path, v.ID) {
			rows = append(rows, v)
		}
	}
	return rows
}
func (d *desk) rebuild() {
	old := d.path
	d.path = nil
	d.cols = nil
	rows := d.roots()
	if d.scope < pruneScope {
		d.conversations(rows)
		rows = d.entryList()
		if d.home {
			old = nil
			if len(d.menus) > 0 {
				old = []string{d.menus[0].group.target().ID}
			}
		}
	}
	for level := 0; ; level++ {
		c := column{rows: rows, title: "CHILDREN"}
		if level == 0 {
			c.title = []string{"TAB", "PANE", "GLOBAL", "MISSING", "DIRECTORY"}[d.scope]
		}
		if level < len(old) {
			pos := slices.IndexFunc(rows, func(e entry) bool { return e.ID == old[level] })
			if pos >= 0 {
				c.pos = pos
			} else {
				old = nil
			}
		}
		d.cols = append(d.cols, c)
		if level > 0 && level >= len(old) {
			break
		}
		e := c.selected()
		if e.ID == "" {
			break
		}
		d.path = append(d.path, e.ID)
		if d.scope < pruneScope {
			break
		}
		rows = d.children(e)
		if len(rows) == 0 {
			break
		}
	}
	if current := d.current().ID; current != d.scrollID {
		d.scrollID = current
		d.scroll = 0
	}
	if d.mode == browse && !d.home {
		if d.editor.GetText() != d.preview() {
			d.editor.SetText(d.preview(), false)
		}
	}
}
func (d *desk) preview() string { return d.displayText(d.current()) }

func (d *desk) displayText(e entry) string {
	if e.Summary != "" && !d.showOriginal {
		return e.Summary
	}
	return e.Text
}
func (d *desk) current() entry {
	if len(d.path) == 0 {
		return entry{}
	}
	return d.cols[len(d.path)-1].selected()
}
func (d *desk) move(n int) {
	if len(d.path) == 0 {
		return
	}
	last := len(d.path) - 1
	c := d.cols[last]
	d.path[last] = c.rows[max(0, min(len(c.rows)-1, c.pos+n))].ID
	d.rebuild()
}
func (d *desk) reset(s scope) {
	d.scope = s
	d.rebuild()
	if d.app != nil && (s == globalScope || s == pruneScope) {
		d.refresh()
	}
}
func (d *desk) begin(e entry) {
	d.draft = e
	d.mode = edit
	d.editor.SetText(e.Text, true)
	d.editor.Focus(nil)
}
func (d *desk) back() {
	d.mode = browse
	d.editor.Blur()
	d.editor.SetText(d.preview(), false)
	d.pending = nil
	d.closed = nil
}
func (d *desk) change(e entry) bool {
	if _, err := call(e.AtPlace.Host, request{Op: "edit", Entry: e}); err != nil {
		d.status = err.Error()
		return false
	}
	d.version++
	e.Revision++
	for i, v := range d.data.Entries {
		if v.ID == e.ID {
			d.data.Entries[i] = e
		}
	}
	d.rebuild()
	return true
}
func (d *desk) save() {
	e := d.draft
	e.Text = d.editor.GetText()
	if strings.TrimSpace(e.Text) == "" {
		d.status = "Write something first"
		return
	}
	if e.ID != "" {
		if !d.change(e) {
			return
		}
	} else {
		r, err := call(e.AtPlace.Host, request{Op: "add", Entry: e})
		if err != nil {
			d.status = err.Error()
			return
		}
		d.version++
		e.ID = r.ID
		e.At = time.Now()
		d.data.Entries = append([]entry{e}, d.data.Entries...)
		if e.Parent == "" && e.NoteAgent == "" && d.scope < pruneScope {
			d.rootKey = e.groupKey()
			d.menus = nil
			d.focus = 1
			d.path = []string{e.ID}
		} else if d.scope < pruneScope && len(d.menus) > 0 {
			d.focus = len(d.menus)
			d.menus[d.focus-1].pos = notesItem
			d.path = []string{e.ID}
		} else if e.Parent == "" {
			d.path = []string{e.ID}
		} else {
			d.path = append(d.path, e.ID)
		}
	}
	d.mode = browse
	d.inList = true
	d.editor.Blur()
	d.rebuild()
	d.status = "Saved"
}
func (d *desk) jump(e entry, op string) {
	if e.ID == "" {
		return
	}
	if dest, ok := d.data.live(e); ok {
		if d.scope == tabScope && e.AtPlace.Tab == d.here.Tab && dest.Tab != d.here.Tab {
			d.status = "Moved · jump from Global with g"
			return
		}
	} else if op == "jump" {
		if d.scope >= pruneScope {
			d.status = "Use Global to recover"
			return
		}
		if d.data.Missing[e.ID] {
			if d.home {
				d.status = "Folder missing · l to review saved history"
				return
			}
			d.askDelete(e, false)
			return
		}
		if e.Harness == "" && e.Parent != "" {
			if p, ok := d.data.get(e.Parent); ok {
				d.jump(p, "jump")
				return
			}
		}
		d.draft = e
		d.mode = confirmRecovery
		return
	}
	client := clientLabel()
	if client == "" {
		d.status = "Cannot identify the active Rex client"
		return
	}
	focusOnly := d.home && (len(d.menus) == 0 || d.menus[0].group.match == nil)
	result, err := call(e.AtPlace.Host, request{Op: op, ID: e.ID, Client: client, FocusOnly: focusOnly})
	if err != nil {
		d.status = err.Error()
		return
	}
	d.status = "Opened in Rex"
	if result.Scrolled {
		d.status = "Opened at prompt"
	} else if op == "jump" && e.Harness != "" && !focusOnly {
		d.status = "Opened pane · prompt position unavailable"
	}
	if op != "jump" {
		d.version++
		d.refresh()
	}
	if os.Getenv("GOD_ORIGIN") != "" {
		if loc, err := origin(os.Getenv("REX_BLOCK")); err == nil && loc.Tab == e.AtPlace.Tab && loc.Host == e.AtPlace.Host {
			var b struct {
				Block struct {
					Layer string `json:"layer_id"`
				}
			}
			if rex(&b, "block", "inspect", os.Getenv("REX_BLOCK"), "--json") == nil {
				_ = api("session.set_layer_state", map[string]string{"session_id": loc.Session, "layer_id": b.Block.Layer, "state": "minimized"}, nil)
			}
		}
	}
}
func (d *desk) askDelete(e entry, bulk bool) {
	if e.ID == "" || d.scope == legacyScope {
		return
	}
	if len(d.data.Offline) > 0 || !d.gathered && len(cfg.Peers) > 0 {
		d.status = "Reconnect all hosts before removing linked history"
		return
	}
	if !bulk && d.scope == pruneScope && !d.data.canPrune(e.ID) {
		d.status = "Branch has live or unverified entries"
		return
	}
	if bulk {
		var list []entry
		for _, v := range d.data.Entries {
			if d.data.canPrune(v.ID) {
				list = append(list, v)
			}
		}
		if len(list) == 0 {
			d.status = "No verified branches to prune"
			return
		}
		d.pending = list
	} else {
		d.pending = d.data.branch(e.ID)
	}
	d.mode = confirmDelete
}
func (d *desk) link(parent entry) {
	child, ok := d.data.get(d.linking)
	if !ok || parent.Harness == "" {
		d.status = "Choose a receiving agent prompt"
		return
	}
	for _, v := range d.data.branch(child.ID) {
		if v.ID == parent.ID {
			d.status = "Cannot create a loop"
			return
		}
	}
	child.Parent, child.Sender = parent.ID, parent.Harness
	if d.change(child) {
		d.linking = ""
		d.status = "Parent linked"
		d.rebuild()
	}
}
func (d *desk) InputHandler() func(*tcell.EventKey, func(tview.Primitive)) {
	return d.editor.InputHandler()
}
func (d *desk) PasteHandler() func(string, func(tview.Primitive)) {
	if d.line != nil {
		return func(text string, focus func(tview.Primitive)) {
			d.line.PasteHandler()(strings.Join(strings.Fields(text), " "), focus)
		}
	}
	if d.mode == edit {
		return d.editor.PasteHandler()
	}
	return nil
}
func (d *desk) key(ev *tcell.EventKey) *tcell.EventKey {
	k, c := ev.Key(), ev.Rune()
	if k != tcell.KeyRune {
		c = 0
	}
	d.status = ""
	if d.mode != browse && !d.gathered && d.app != nil {
		// A modal may have interrupted the initial cross-host load.
		defer func() {
			if d.mode == browse {
				d.refresh()
			}
		}()
	}
	if d.line != nil {
		d.lineKey(ev)
		return nil
	}
	if d.mode == browse {
		d.syncInvokingPane()
	}
	if d.home && d.mode == browse && d.resumeKey(k, c) {
		return nil
	}
	e := d.current()
	switch d.mode {
	case edit:
		switch k {
		case tcell.KeyCtrlS:
			d.save()
		case tcell.KeyEscape, tcell.KeyCtrlC:
			if d.editor.GetText() != d.draft.Text {
				d.mode = confirmLeave
			} else {
				d.back()
			}
		default:
			return ev
		}
	case confirmLeave:
		d.mode = edit
		if c == 's' || k == tcell.KeyCtrlS {
			d.save()
		} else if c == 'd' {
			d.back()
		}
	case confirmDelete:
		if c == 'a' && d.closed != nil {
			if d.closed.policy == pruneDefault {
				d.closed.policy = pruneAllClosed
			} else {
				d.closed.policy = pruneDefault
			}
			return nil
		}
		if c == 'y' {
			if d.closed != nil && len(d.closed.selected()) == 0 {
				return nil
			}
			d.version++
			var err error
			if d.closed != nil {
				err = d.closed.selected().apply(d.closed.policy)
			} else {
				err = removeRecords(d.pending, d.scope == pruneScope)
			}
			if err != nil {
				d.status = err.Error()
			} else {
				d.status = "Removed"
			}
		}
		d.back()
		d.refresh()
	case confirmRecovery:
		d.mode = browse
		if c == 'y' {
			if _, err := resumeCommand(d.draft); err == nil {
				d.jump(d.draft, "recover")
			} else {
				d.status = err.Error()
			}
		} else if c == 'f' {
			d.jump(d.draft, "fresh")
		}
	case correctSender:
		d.mode = browse
		if c == 'm' {
			e.Parent, e.Sender = "", ""
			d.change(e)
		}
		if c == 'u' {
			e.Parent, e.Sender = "", "?"
			d.change(e)
		}
		if c == 'p' {
			d.linking = e.ID
			d.reset(globalScope)
		}
	case showHelp:
		d.mode = d.help.key(k, c)
	case showInfo:
		d.mode = browse
	case browse:
		switch {
		case c == ' ' && e.Summary != "":
			d.showOriginal = !d.showOriginal
			d.scroll = 0
			d.rebuild()
		case c == 'i' && e.ID != "":
			d.mode = showInfo
		case c == '?':
			d.help = d.currentHelp()
			d.mode = showHelp
		case d.linking != "" && (k == tcell.KeyEscape || c == 'q'):
			d.linking = ""
			d.rebuild()
		case k == tcell.KeyEscape && !d.home:
			d.goHome()
		case c == 'q' || k == tcell.KeyEscape || k == tcell.KeyCtrlC:
			d.app.Stop()
		case k == tcell.KeyTab && d.scope < pruneScope:
			if d.inList {
				d.focus = 0
				d.inList = false
			} else {
				d.right()
			}
		case c == 'j' || k == tcell.KeyDown || c == 'k' || k == tcell.KeyUp:
			n := 1
			if c == 'k' || k == tcell.KeyUp {
				n = -1
			}
			if d.scope < pruneScope && !d.inList {
				d.moveMenu(n)
			} else {
				d.move(n)
			}
		case c == 'h' || k == tcell.KeyLeft:
			if d.scope < pruneScope && !d.inList && d.focus == 0 && d.linking == "" {
				d.goHome()
			} else if d.scope < pruneScope {
				d.left()
			} else if len(d.path) > 1 {
				d.path = d.path[:len(d.path)-1]
				d.rebuild()
			}
		case c == 'l' || k == tcell.KeyRight:
			if d.scope < pruneScope {
				d.right()
			} else if len(d.cols) > len(d.path) && len(d.path) > 0 {
				d.path = append(d.path, d.cols[len(d.path)].selected().ID)
				d.rebuild()
			}
		case k == tcell.KeyPgUp || k == tcell.KeyPgDn || k == tcell.KeyCtrlF || k == tcell.KeyCtrlB:
			if d.scope >= pruneScope {
				return ev
			}
			n := max(1, d.pageLines-1)
			if k == tcell.KeyPgUp || k == tcell.KeyCtrlB {
				n = -n
			}
			d.scroll = max(0, min(d.scroll+n, d.scrollMax))
		case c == 't':
			d.reset(tabScope)
		case c == 'p':
			d.reset(paneScope)
		case c == 'g':
			d.reset(globalScope)
		case c == 'a':
			d.all = !d.all
			d.rebuild()
		case c == 'b':
			if d.scope >= pruneScope {
				d.thread = !d.thread
			} else if d.onlyFrom != "" {
				d.onlyFrom = ""
			} else if e.Harness != "" {
				d.onlyFrom = e.ID
				d.onlyAgent = e.groupKey()
				d.focus = len(d.menus)
				d.inList = false
			}
			d.rebuild()
		case c == 'r':
			d.refresh()
		case k == tcell.KeyEnter && d.scope < pruneScope && !d.inList:
			if agent, closed := d.closedAgent(); closed {
				d.jump(agent, "jump")
			} else {
				d.right()
			}
		case k == tcell.KeyEnter && d.linking != "":
			d.link(e)
		case c == 'v' && d.scope != legacyScope:
			d.legacyScopeFrom, d.legacyPath = d.scope, slices.Clone(d.path)
			d.loadLegacy()
			d.reset(legacyScope)
		case d.scope == legacyScope:
			if c == 'm' && e.ID != "" && len(d.legacyPath) > 0 {
				d.path = d.legacyPath
				d.reset(d.legacyScopeFrom)
				parent := d.current()
				if parent.ID != "" && parent.ID == d.legacyPath[len(d.legacyPath)-1] {
					d.begin(entry{Text: e.Text, Parent: parent.ID, AtPlace: parent.AtPlace, Current: parent.Current})
				} else {
					d.status = "Original entry unavailable"
				}
			} else if c == 'n' && e.ID != "" {
				d.reset(tabScope)
				d.begin(entry{Text: e.Text, AtPlace: d.here})
			}
		case c == 'X' && d.linking == "":
			s, err := gatherFor("prune-preview")
			if err != nil {
				d.status = err.Error()
			} else {
				d.reviewClosed(s)
			}
		case c == 'x':
			d.reset(pruneScope)
		case c == 'D' && d.scope == pruneScope:
			d.askDelete(e, true)
		case c == 'N':
			if d.scope == pruneScope {
				d.reset(tabScope)
			}
			d.begin(entry{AtPlace: d.here})
		case c == 'n':
			if d.scope == pruneScope {
				d.reset(tabScope)
			}
			d.begin(d.newNote())
		case e.ID == "":
			return nil
		case c == 'm':
			d.begin(entry{Parent: e.ID, AtPlace: e.AtPlace, Current: e.Current})
		case c == 'e' && e.Harness == "":
			d.begin(e)
		case c == 'c':
			e.Complete = !e.Complete
			d.change(e)
		case c == 'd':
			d.askDelete(e, false)
		case c == 's' && e.Harness != "":
			d.mode = correctSender
		case k == tcell.KeyEnter:
			d.jump(e, "jump")
		}
	}
	return nil
}
