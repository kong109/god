package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gofrs/flock"
)

// A pane can be reused. Only a particular harness conversation on a particular
// host can be ignored. Retain a fingerprint so the original history can go away.
type actor struct{ Harness, Key string }

func conversation(host, harness, thread string) actor {
	if host == "" || harness == "" || thread == "" {
		return actor{}
	}
	return actor{harness, digest("agent\x00" + host + "\x00" + harness + "\x00" + thread)}
}
func (e entry) actor() actor { return conversation(e.AtPlace.Host, e.groupKey().harness, e.Thread) }
func nodeKey(id string) string {
	if id == "" {
		return ""
	}
	return digest("node\x00" + id)
}

// A root owns its own set so disabling it leaves independently ignored
// conversations alone. Sets contain only hashes, including across hosts.
type ignoreSet map[string]bool

func (j *journal) ignored(key string) bool {
	for _, set := range j.Ignored {
		if set[key] {
			return true
		}
	}
	return false
}
func (j *journal) suppress(e entry, parentThread string) bool {
	key := e.actor().Key
	parent := conversation(e.AtPlace.Host, e.Harness, parentThread).Key
	skip := false
	for _, set := range j.Ignored {
		if set[key] || set[parent] || set[nodeKey(e.Parent)] {
			if key != "" {
				set[key] = true
			}
			skip = true
		}
	}
	return skip
}

func (j *journal) applyIgnore(root string, on bool, known ignoreSet) (ignoreSet, int) {
	if !on {
		delete(j.Ignored, root)
		return nil, 0
	}
	if j.Ignored == nil {
		j.Ignored = map[string]ignoreSet{}
	}
	set := j.Ignored[root]
	if set == nil {
		set = ignoreSet{}
		j.Ignored[root] = set
	}
	set[root] = true
	maps.Copy(set, known)
	// Newly discovered delegates can themselves have older prompts, annotations
	// or handoffs in this book. Repeat until no new conversations or nodes match.
	for {
		before := len(set)
		for _, e := range j.Entries {
			key := e.actor().Key
			if set[key] || set[nodeKey(e.Parent)] || set[nodeKey(e.ID)] {
				set[nodeKey(e.ID)] = true
				if key != "" {
					set[key] = true
				}
			}
		}
		if len(set) == before {
			break
		}
	}
	n := len(j.Entries)
	j.Entries = slices.DeleteFunc(j.Entries, func(e entry) bool { return set[nodeKey(e.ID)] })
	return set, n - len(j.Entries)
}

var controlPrompt = regexp.MustCompile(`(?i)^\s*[/$]god\s+ignore(?:\s+(?:on|off|status))?\s*$`)

func isControl(e entry) bool {
	text := strings.TrimSpace(e.Text)
	if controlPrompt.MatchString(text) {
		return true
	}
	return e.Harness == "opencode" && strings.HasPrefix(text, "The user invoked the /god control command with arguments ") ||
		strings.HasPrefix(text, "Use the shell in this agent's Rex pane. For a direct request to ")
}

var fingerprint = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (j *journal) identify(block string, args []string) (actor, error) {
	if !strings.HasPrefix(block, "block:") || cfg.Local.ID == "" {
		return actor{}, errors.New("run inside an enrolled Rex agent pane")
	}
	harness := ""
	switch {
	case len(args) == 3 && args[0] == "--agent":
		if a := conversation(cfg.Local.ID, args[1], args[2]); a.Key != "" && icons[a.Harness] != "" && a.Harness != "?" {
			return a, nil
		}
		return actor{}, errors.New("invalid agent identity")
	case len(args) == 2 && args[0] == "--harness":
		harness = args[1]
	case len(args) != 0:
		return actor{}, errors.New(ignoreUsage)
	}
	if id := os.Getenv("CODEX_THREAD_ID"); id != "" && (harness == "" || harness == "codex") {
		return conversation(cfg.Local.ID, "codex", id), nil
	}
	if a := j.Active[block]; a.Key != "" && (harness == "" || a.Harness == harness) {
		return a, nil
	}
	return actor{}, errors.New("no current conversation identified, submit a prompt first or supply --agent HARNESS THREAD_ID")
}

const ignoreUsage = "usage: god-notes ignore [on|off|status] [--agent HARNESS THREAD_ID]"

func ignore(args []string) error {
	mode := "toggle"
	if len(args) > 0 && !strings.HasPrefix(args[0], "--") {
		mode, args = args[0], args[1:]
		if mode != "on" && mode != "off" && mode != "status" {
			return errors.New(ignoreUsage)
		}
	}
	if err := os.MkdirAll(rootDir(), 0700); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(rootDir(), "ignore.lock"))
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Unlock()
	j, err := loadBook()
	if err != nil {
		return err
	}
	a, err := j.identify(actualBlock(), args)
	if err != nil {
		return err
	}
	var removed int
	var failed []string
	if mode != "status" {
		on := mode == "on" || mode == "toggle" && !j.ignored(a.Key)
		if !on && j.ignored(a.Key) && j.Ignored[a.Key] == nil {
			fmt.Printf("Ignore ON · %s · inherited from an ignored parent\n", a.Harness)
			return nil
		}
		// Stop capture here first. Propagate hashes until even handoffs that
		// cross back to an earlier host have been accounted for.
		hosts := append([]peer{cfg.Local}, cfg.Peers...)
		known := ignoreSet{a.Key: true}
		for {
			changed := false
			for i, h := range hosts {
				if slices.Contains(failed, h.Name) {
					continue
				}
				r, err := call(h.ID, request{Op: "ignore", ID: a.Key, Enable: on, Known: known})
				if err != nil {
					if i == 0 {
						return err
					}
					failed = append(failed, h.Name)
					continue
				}
				removed += r.Removed
				old := len(known)
				maps.Copy(known, r.Known)
				if i > 0 && len(known) > old {
					changed = true
				}
			}
			if !changed {
				break
			}
		}
		j, err = loadBook()
		if err != nil {
			return err
		}
		if on {
			mode = "on"
		} else {
			mode = "off"
		}
	}
	status := "OFF"
	if j.ignored(a.Key) {
		status = "ON"
	}
	fmt.Printf("Ignore %s · %s", status, a.Harness)
	if mode != "status" {
		fmt.Printf(" · removed %d entries", removed)
	}
	if j.ignored(a.Key) && j.Ignored[a.Key] == nil {
		fmt.Print(" · inherited from an ignored parent")
	}
	if j.Paused {
		fmt.Print(" · host capture paused")
	}
	fmt.Println()
	if len(failed) > 0 {
		return fmt.Errorf("incomplete on %s, retry with ignore %s", strings.Join(failed, ", "), mode)
	}
	return nil
}
