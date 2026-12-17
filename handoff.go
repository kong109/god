package main

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Recognize only structured launch envelopes. A generated brief names no
// sender. Never open that path or infer a parent from the folder or time.
var generatedBrief = regexp.MustCompile(`^Read and follow the instructions in \.lane/brief-[0-9]{8}T[0-9]{9}Z-[0-9]+-[0-9a-f]{16}\.md\.$`)
var workerKickoff = regexp.MustCompile(`^Read (?:[a-zA-Z]:)?[/\\][^\r\n]*[/\\]poteto-mode[/\\]worker\.md before anything else\.(?:\s|$)`)

func (e *entry) classifyEnvelope() {
	if e.Harness == "" || e.Revision != 0 || e.Parent != "" || (e.Sender != "" && e.Sender != "?") {
		return
	}
	if e.Harness == "claude" {
		if sender := claudeSender(e.Text); sender != "" {
			e.Sender = sender
			return
		}
	}
	text := strings.TrimSpace(e.Text)
	if generatedBrief.MatchString(text) || workerKickoff.MatchString(text) || launcherRun(text) != "" {
		e.Sender = "?"
	}
}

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

func launcherRun(text string) string {
	text = strings.TrimSpace(text)
	const end = " and carry it out. Its last section is the pane protocol; follow it exactly."
	const retry = "Your last turn ended without "
	var path string
	switch {
	case strings.HasPrefix(text, "Read ") && strings.HasSuffix(text, end):
		path = strings.TrimSuffix(strings.TrimPrefix(text, "Read "), end)
		if filepath.Base(path) != "brief.md" {
			return ""
		}
	case strings.HasPrefix(text, retry):
		path, _, _ = strings.Cut(strings.TrimPrefix(text, retry), " or ")
		dir := filepath.Dir(path)
		want := retry + filepath.Join(dir, "result.md") + " or " + filepath.Join(dir, "question.md") +
			". Reread " + filepath.Join(dir, "brief.md") +
			" and finish it: write your final report to result.md, or the blocking question to question.md."
		if text != want {
			return ""
		}
	default:
		return ""
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsAny(path, "\r\n") {
		return ""
	}
	return filepath.Dir(path)
}

// A worker may not inherit the launcher's custom run directory. Only accept
// the configured root, the default, or a directory contained in this home.
func trustedRoot(root string) bool {
	actual, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	for _, base := range []string{os.Getenv("PSTACK_PANES_DIR"), filepath.Join(os.TempDir(), "pstack-panes")} {
		if filepath.IsAbs(base) {
			if resolved, err := filepath.EvalSymlinks(base); err == nil && actual == resolved {
				return true
			}
		}
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return false
	}
	base, err := filepath.EvalSymlinks(home)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(base, actual)
	return err == nil && filepath.IsLocal(rel)
}

func paneOrigin(e entry) *paneLaunch {
	run := launcherRun(e.Text)
	if run == "" {
		return nil
	}
	unknown := &paneLaunch{}
	if e.AtPlace.Block == "" || !trustedRoot(filepath.Dir(run)) {
		return unknown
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
		// A retry can outlive state.json. Require the same run, receiving
		// conversation and original block before reusing a confirmed link.
		run := launcherRun(e.Text)
		for i := len(j.Entries) - 1; i >= 0; i-- {
			p := &j.Entries[i]
			if p.sameThread(*e) && p.AtPlace.Block == e.AtPlace.Block && p.Parent != "" && p.At.Before(e.At) && launcherRun(p.Text) == run && run != "" {
				e.Sender, e.Parent = p.Sender, p.Parent
				break
			}
		}
		return true
	}
	active := j.Active[source.block]
	var parent *entry
	for i := range j.Entries {
		p := &j.Entries[i]
		if p.Harness == "" || p.Sender == "system" || p.AtPlace.Host != e.AtPlace.Host || p.pane() != source.block || p.At.After(source.at) || p.At.IsZero() {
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
