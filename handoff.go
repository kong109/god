package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// A pane launcher may start a harness with a brief as the initial argument,
// bypassing tracked sends. Its short-lived state identifies both Rex blocks.
// Only consult metadata for the exact launcher prompt. Never open the brief.
type paneLaunch struct {
	block string
	at    time.Time
}

func localBlock(ref string) string {
	if strings.HasPrefix(ref, "block:") {
		return ref
	}
	encoded, ok := strings.CutPrefix(ref, "rex:1:")
	if !ok {
		return ""
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	var v struct {
		V             int
		Host, BlockID string
	}
	if json.Unmarshal(data, &v) != nil || v.V != 1 || v.Host != "" || !strings.HasPrefix(v.BlockID, "block:") {
		return ""
	}
	return v.BlockID
}

func paneOrigin(e entry) *paneLaunch {
	const end = " and carry it out. Its last section is the pane protocol; follow it exactly."
	text := strings.TrimSpace(e.Text)
	if !strings.HasPrefix(text, "Read ") || !strings.HasSuffix(text, end) {
		return nil
	}
	path := strings.TrimSuffix(strings.TrimPrefix(text, "Read "), end)
	if !filepath.IsAbs(path) || filepath.Base(path) != "brief.md" || filepath.Clean(path) != path {
		return nil
	}
	run := filepath.Dir(path)
	root := os.Getenv("PSTACK_PANES_DIR")
	if root == "" {
		root = filepath.Join(os.TempDir(), "pstack-panes")
	}
	// macOS /var and /private/var name the same temporary directory.
	unknown := &paneLaunch{}
	actual, err := filepath.EvalSymlinks(root)
	if err != nil || (filepath.Dir(run) != actual && filepath.Dir(run) != filepath.Clean(root)) {
		if filepath.Base(filepath.Dir(run)) == "pstack-panes" {
			return unknown
		}
		return nil
	}
	info, err := os.Lstat(run)
	if err != nil || !info.IsDir() {
		return unknown
	}
	state := filepath.Join(run, "state.json")
	info, err = os.Lstat(state)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 128<<10 {
		return unknown
	}
	f, err := os.Open(state)
	if err != nil {
		return unknown
	}
	defer f.Close()
	var s struct {
		Name, Mux, Harness, Run string
		StartedAt               time.Time
		IDs                     struct{ Pane string }
		Parent                  struct{ Mux, Pane string }
	}
	if json.NewDecoder(io.LimitReader(f, 128<<10)).Decode(&s) != nil || s.Name != filepath.Base(run) || s.Run != run || s.Mux != "rex" || s.Parent.Mux != "rex" || s.Harness != e.Harness || s.StartedAt.IsZero() || s.StartedAt.After(e.At) {
		return unknown
	}
	if localBlock(s.IDs.Pane) != e.AtPlace.Block {
		return unknown
	}
	parent := localBlock(s.Parent.Pane)
	if parent == "" || parent == e.AtPlace.Block {
		return unknown
	}
	return &paneLaunch{parent, s.StartedAt}
}

// Match the most recent request on the exact launcher block at launch time.
// A worker may spend minutes waiting for approval while its parent moves on.
func (j *journal) linkLaunch(e *entry) bool {
	source := e.launch
	if source == nil || e.Parent != "" {
		return true
	}
	e.Sender = "?"
	if source.block == "" {
		return true
	}
	active := j.Active[source.block]
	var parent *entry
	for i := range j.Entries {
		p := &j.Entries[i]
		if p.Harness == "" || p.AtPlace.Host != e.AtPlace.Host || p.pane() != source.block || p.At.After(source.at) || p.At.IsZero() {
			continue
		}
		if parent == nil || p.At.After(parent.At) {
			parent = p
		}
	}
	if parent != nil && (active.Key == "" || parent.actor() == active) {
		e.Sender, e.Parent = parent.Harness, parent.ID
	} else if active.Key != "" {
		e.Sender = active.Harness
		// Suppress launches even after an ignored parent's records are removed.
		for _, set := range j.Ignored {
			if set[active.Key] {
				if k := e.actor().Key; k != "" {
					set[k] = true
				}
				return false
			}
		}
	}
	return true
}
