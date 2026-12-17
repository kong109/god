package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

type location struct {
	Host    string
	Session string `json:"session_id"`
	Tab     string `json:"window_id"`
	Block   string `json:"block_id"`
	Dir     string
}
type entry struct {
	launch                  *paneLaunch
	ID, Parent              string
	At                      time.Time
	AtPlace                 location
	Harness, Thread, Sender string
	NoteAgent               string `json:",omitempty"`
	Next                    bool   `json:",omitempty"`
	Text                    string
	Complete                bool
	Revision                int
	// Current tracks a replacement pane without rewriting capture history.
	Current      string
	Summary      string `json:",omitempty"`
	SummaryState string `json:",omitempty"`
}

func (e entry) pane() string {
	if e.Current != "" {
		return e.Current
	}
	return e.AtPlace.Block
}
func (e entry) sameThread(other entry) bool {
	return e.Thread != "" && e.groupKey() == other.groupKey()
}

type pending struct {
	ID, Block, Parent, Sender, Digest string
	Until                             time.Time
}
type journal struct {
	Entries []entry
	Pending []pending
	Paused  bool
	Active  map[string]actor     `json:",omitempty"`
	Ignored map[string]ignoreSet `json:",omitempty"`
}

func uid() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func digest(s string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")))))
}
func rootDir() string {
	root := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(root) {
		home, err := os.UserHomeDir()
		if err != nil {
			panic(err)
		}
		root = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(root, "god")
}
func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
func saveJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".god-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(v)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
func loadBook() (journal, error) {
	var j journal
	err := readJSON(filepath.Join(rootDir(), "history.json"), &j)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return j, err
}
func updateBook(fn func(*journal) error) error {
	path := filepath.Join(rootDir(), "history.json")
	if err := os.MkdirAll(rootDir(), 0700); err != nil {
		return err
	}
	lock := flock.New(path + ".lock")
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Unlock()
	j, err := loadBook()
	if err != nil {
		return err
	}
	j.Pending = slices.DeleteFunc(j.Pending, func(p pending) bool { return time.Now().After(p.Until) })
	if err := fn(&j); err != nil {
		return err
	}
	return saveJSON(path, &j)
}
func (j *journal) find(id string) *entry {
	for i := range j.Entries {
		if j.Entries[i].ID == id {
			return &j.Entries[i]
		}
	}
	return nil
}
func (j *journal) receive(e entry, parentThread string) string {
	if parentThread == "" && e.AtPlace.Block != "" {
		if j.Active == nil {
			j.Active = map[string]actor{}
		}
		j.Active[e.AtPlace.Block] = e.actor()
	}
	if j.Paused {
		return ""
	}
	for i, p := range j.Pending {
		if p.Block == e.AtPlace.Block && p.Digest == digest(e.Text) && time.Now().Before(p.Until) {
			e.Parent, e.Sender, e.ID = p.Parent, p.Sender, p.ID
			j.Pending = slices.Delete(j.Pending, i, i+1)
			break
		}
	}
	if e.Parent == "" && parentThread != "" {
		for i := len(j.Entries) - 1; i >= 0; i-- {
			p := j.Entries[i]
			if p.Thread == parentThread && p.Harness == e.Harness && p.AtPlace.Host == e.AtPlace.Host {
				e.Parent, e.Sender = p.ID, p.Harness
				break
			}
		}
	}
	if !j.linkLaunch(&e) || j.suppress(e, parentThread) || isControl(e) || j.find(e.ID) != nil {
		return ""
	}
	// A resumed thread may occupy a replacement pane.
	for i, prev := range j.Entries {
		if prev.sameThread(e) && prev.pane() != e.AtPlace.Block {
			j.Entries[i].Current = e.AtPlace.Block
		}
	}
	j.Entries = append(j.Entries, e)
	return e.ID
}
func (j *journal) change(e entry) error {
	old := j.find(e.ID)
	if old == nil {
		return errors.New("entry has been removed")
	}
	if old.Revision != e.Revision {
		return errors.New("entry changed elsewhere, refresh and retry")
	}
	if e.Parent != "" && e.Parent == e.ID {
		return errors.New("cannot link an entry to itself")
	}
	if old.Harness == "" {
		if strings.TrimSpace(e.Text) == "" {
			return errors.New("empty note")
		}
		old.Text = e.Text
	}
	old.Complete, old.Parent, old.Sender = e.Complete, e.Parent, e.Sender
	old.Revision++
	return nil
}
