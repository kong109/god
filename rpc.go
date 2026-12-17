package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type snapshot struct {
	Entries  []entry
	Live     map[string]location
	Missing  map[string]bool
	Prunable map[string]pruneReason `json:",omitempty"`
	Closed   map[string]pruneReason `json:",omitempty"`
	Work     map[string]workspace   `json:",omitempty"`
	Activity map[string]string      `json:",omitempty"`
	Offline  []string
	Paused   bool
}

func snapshotHere() (snapshot, error) { return snapshotFor("read") }

func snapshotFor(op string) (snapshot, error) {
	j, err := loadBook()
	if err != nil {
		return snapshot{}, err
	}
	result := snapshot{Entries: j.Entries, Missing: map[string]bool{}, Paused: j.Paused}
	// Apply new envelope recognition to earlier captures in memory. Leave
	// history, explicit links and previously corrected senders untouched.
	for i := range result.Entries {
		result.Entries[i].classifyEnvelope()
	}
	ids := map[string]bool{}
	for _, e := range j.Entries {
		if e.pane() != "" {
			ids[e.pane()] = true
		}
	}
	var blocks []string
	for id := range ids {
		blocks = append(blocks, id)
	}
	var absent map[string]bool
	result.Live, absent, err = lookupBlocks(blocks)
	if err != nil {
		return snapshot{}, err
	}
	if op == "prune-preview" || op == "overview" {
		result.Closed = map[string]pruneReason{}
	}
	if op == "prune-preview" {
		// Older dashboards allocate Prunable only for previews and select
		// every ID in it. Keep it limited to the original default selection.
		result.Prunable = map[string]pruneReason{}
	}
	checkouts := map[string]pruneReason{}
	checked := map[string]bool{}
	for _, e := range j.Entries {
		dir := e.AtPlace.Dir
		closed := e.AtPlace.Host == cfg.Local.ID && absent[e.pane()]
		if op == "prune-preview" && closed {
			if _, ok := checkouts[dir]; !ok {
				checkouts[dir] = classifyDirectory(dir)
			}
			reason := checkouts[dir]
			result.Closed[e.ID] = reason
			if reason == missingDirectory || reason == mainCheckout {
				result.Prunable[e.ID] = reason
			}
		}
		if op == "prune-preview" {
			continue
		}
		if dir == "" {
			continue
		}
		if _, ok := checked[dir]; !ok {
			_, err := os.Stat(dir)
			checked[dir] = errors.Is(err, os.ErrNotExist)
		}
		if checked[dir] {
			result.Missing[e.ID] = true
			if op == "overview" && closed && filepath.IsAbs(dir) {
				result.Closed[e.ID] = missingDirectory
			}
		}
	}
	if op == "overview" {
		result.describe(j.Active)
	}
	return result, nil
}
func (s snapshot) get(id string) (entry, bool) {
	for _, e := range s.Entries {
		if e.ID == id {
			return e, true
		}
	}
	return entry{}, false
}
func (s snapshot) live(e entry) (location, bool) {
	l, ok := s.Live[e.pane()]
	return l, ok && l.Host == e.AtPlace.Host
}
func (s snapshot) branch(id string) []entry {
	ids := map[string]bool{id: true}
	var entries []entry
	for {
		n := len(ids)
		for _, e := range s.Entries {
			if ids[e.Parent] {
				ids[e.ID] = true
			}
		}
		if len(ids) == n {
			break
		}
	}
	for _, e := range s.Entries {
		if ids[e.ID] {
			entries = append(entries, e)
		}
	}
	return entries
}
func (s snapshot) canPrune(id string) bool {
	if !s.Missing[id] || len(s.Offline) > 0 {
		return false
	}
	for _, e := range s.branch(id) {
		if _, ok := s.live(e); ok || !s.Missing[e.ID] {
			return false
		}
	}
	return true
}

type request struct {
	Host, Op, ID, Client, Block, Text string
	Entry                             entry
	Pending                           pending
	Remove                            map[string]int
	Closed                            pruneGroup  `json:",omitempty"`
	Policy                            prunePolicy `json:",omitempty"`
	Prune                             bool
	Relay                             bool
	FocusOnly                         bool `json:",omitempty"`
	Enable                            bool
	Known                             ignoreSet `json:",omitempty"`
}
type response struct {
	Error    string
	Data     snapshot
	Host, ID string
	Known    ignoreSet `json:",omitempty"`
	Removed  int
	Scrolled bool `json:",omitempty"`
}

func call(host string, req request) (response, error) {
	target, err := cfg.host(host)
	if err != nil {
		return response{}, err
	}
	req.Host = target.ID
	if target.ID == cfg.Local.ID {
		return handle(req)
	}
	if target.Via != "" {
		if req.Relay {
			return response{}, errors.New("invalid route")
		}
		target, err = cfg.host(target.Via)
		if err != nil {
			return response{}, err
		}
		req.Relay = true
	}
	b, err := json.Marshal(req)
	if err != nil {
		return response{}, err
	}
	payload, _ := json.Marshal(map[string]any{"action": "god_history", "args": map[string]string{"request": string(b)}})
	var result struct {
		Result struct {
			Body string `json:"body"`
		}
	}
	if err = rexCall(target.Route, payload, &result, "api", "call", "client.action", "-"); err != nil {
		return response{}, err
	}
	var r response
	if err = json.Unmarshal([]byte(result.Result.Body), &r); err != nil {
		return r, err
	}
	if r.Error != "" {
		return r, errors.New(r.Error)
	}
	if r.Host != req.Host {
		return r, errors.New("host identity mismatch")
	}
	return r, nil
}
func handle(q request) (response, error) {
	r := response{Host: cfg.Local.ID}
	if q.Host != cfg.Local.ID {
		if q.Relay {
			return call(q.Host, q)
		}
		return r, errors.New("wrong destination host")
	}
	switch q.Op {
	case "ignore":
		if !fingerprint.MatchString(q.ID) {
			return r, errors.New("invalid ignore key")
		}
		for key, value := range q.Known {
			if !value || !fingerprint.MatchString(key) {
				return r, errors.New("invalid ignore set")
			}
		}
		err := updateBook(func(j *journal) error {
			r.Known, r.Removed = j.applyIgnore(q.ID, q.Enable, q.Known)
			return nil
		})
		return r, err
	case "ping":
		return r, nil
	case "read", "prune-preview", "overview":
		data, err := snapshotFor(q.Op)
		r.Data = data
		return r, err
	case "add":
		e := q.Entry
		if e.Harness != "" || strings.TrimSpace(e.Text) == "" || e.AtPlace.Host != cfg.Local.ID {
			return r, errors.New("invalid note")
		}
		e.ID = uid()
		e.At = time.Now().UTC()
		r.ID = e.ID
		return r, updateBook(func(j *journal) error {
			if e.Parent != "" && j.find(e.Parent) == nil {
				return errors.New("parent no longer available")
			}
			j.Entries = append(j.Entries, e)
			return nil
		})
	case "edit":
		return r, updateBook(func(j *journal) error { return j.change(q.Entry) })
	case "prune-closed":
		now, err := snapshotFor("prune-preview")
		if err != nil {
			return r, err
		}
		return r, updateBook(func(j *journal) error { return j.pruneClosed(q.Closed, now.eligible(q.Policy)) })
	case "remove":
		if q.Prune {
			now, err := snapshotHere()
			if err != nil {
				return r, err
			}
			for id := range q.Remove {
				if !now.canPrune(id) {
					return r, errors.New("prune eligibility changed")
				}
			}
		}
		return r, updateBook(func(j *journal) error {
			for id, rev := range q.Remove {
				e := j.find(id)
				if e == nil || e.Revision != rev {
					return errors.New("history changed, review again")
				}
			}
			for _, e := range j.Entries {
				_, p := q.Remove[e.Parent]
				_, c := q.Remove[e.ID]
				if p && !c {
					return errors.New("new child found, review again")
				}
			}
			j.Entries = slices.DeleteFunc(j.Entries, func(e entry) bool { _, ok := q.Remove[e.ID]; return ok })
			return nil
		})
	case "deliver":
		p := q.Pending
		if !strings.HasPrefix(p.Block, "block:") || strings.TrimSpace(q.Text) == "" {
			return r, errors.New("specify destination block and prompt")
		}
		if _, err := origin(p.Block); err != nil {
			return r, err
		}
		if err := checkReceiver(p.Block); err != nil {
			return r, err
		}
		p.ID = uid()
		p.Digest = digest(q.Text)
		p.Until = time.Now().Add(2 * time.Minute)
		if err := updateBook(func(j *journal) error {
			if j.Paused {
				return errors.New("capture paused at destination")
			}
			j.Pending = append(j.Pending, p)
			return nil
		}); err != nil {
			return r, err
		}
		err := rexCall("", []byte(q.Text), nil, "send", "-b", p.Block, "--submit")
		if err != nil {
			_ = updateBook(func(j *journal) error {
				j.Pending = slices.DeleteFunc(j.Pending, func(o pending) bool { return o.ID == p.ID })
				return nil
			})
		}
		r.ID = p.ID
		return r, err
	case "jump", "recover", "fresh":
		j, err := loadBook()
		if err != nil {
			return r, err
		}
		e := j.find(q.ID)
		if e == nil {
			return r, errors.New("entry unavailable")
		}
		dest, err := resolve([]string{e.pane()})
		if err != nil {
			return r, err
		}
		to, ok := dest[e.pane()]
		if !ok {
			if q.Op == "jump" {
				return r, errors.New("pane closed, refresh to recover")
			}
			to, err = recoverPane(*e, q.Op == "fresh")
			if err != nil {
				return r, err
			}
		}
		if err := jump(to, q.Client); err != nil {
			return r, err
		}
		if ok && q.Op == "jump" && !q.FocusOnly {
			r.Scrolled = j.scrollPrompt(*e, to, q.Client)
		}
		return r, nil
	default:
		return r, errors.New("unknown dashboard operation")
	}
}

func gather() (snapshot, error) { return gatherFor("read") }

func gatherFor(op string) (snapshot, error) {
	s, err := snapshotFor(op)
	if err != nil {
		return s, err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, h := range cfg.Peers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := call(h.ID, request{Op: op})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				s.Offline = append(s.Offline, h.Name)
				return
			}
			s.Entries = append(s.Entries, r.Data.Entries...)
			for key, v := range r.Data.Work {
				s.Work[key] = v
			}
			for id, v := range r.Data.Activity {
				s.Activity[id] = v
			}
			for b, v := range r.Data.Live {
				s.Live[b] = v
			}
			for id, v := range r.Data.Prunable {
				s.Prunable[id] = v
			}
			for id, v := range r.Data.Closed {
				s.Closed[id] = v
			}
			for id, v := range r.Data.Missing {
				s.Missing[id] = v
			}
		}()
	}
	wg.Wait()
	slices.SortStableFunc(s.Entries, func(a, b entry) int { return b.At.Compare(a.At) })
	return s, nil
}
func (s snapshot) verifyRemoval(entries []entry, prune bool) error {
	if len(s.Offline) > 0 {
		return errors.New("reconnect all hosts before deleting")
	}
	selected := map[string]bool{}
	for _, v := range entries {
		current, ok := s.get(v.ID)
		if !ok || current.Revision != v.Revision || current.Parent != v.Parent || current.AtPlace.Host != v.AtPlace.Host || (prune && !s.canPrune(v.ID)) {
			return errors.New("history or worktree changed, review again")
		}
		selected[v.ID] = true
	}
	for _, v := range s.Entries {
		if selected[v.Parent] && !selected[v.ID] {
			return errors.New("new child found, review again")
		}
	}
	return nil
}
func removeRecords(entries []entry, prune bool) error {
	now, err := gather()
	if err != nil {
		return err
	}
	if err = now.verifyRemoval(entries, prune); err != nil {
		return err
	}

	groups := map[string]map[string]int{}
	for _, e := range entries {
		h := e.AtPlace.Host
		if groups[h] == nil {
			groups[h] = map[string]int{}
		}
		groups[h][e.ID] = e.Revision
	}
	var failures []string
	for host, ids := range groups {
		if _, err := call(host, request{Op: "remove", Remove: ids, Prune: prune}); err != nil {
			p, _ := cfg.host(host)
			failures = append(failures, p.Name)
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("deletion pending on %s, refresh and review", strings.Join(failures, ", "))
	}
	return nil
}
