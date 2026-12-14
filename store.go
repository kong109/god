package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

type note struct {
	Created time.Time `json:"created"`
	Text    string    `json:"text"`
}

type notebook struct {
	Directory string `json:"directory"`
	Notes     []note `json:"notes"`
}

type store struct {
	dir, path string
}

func openStore(root, cwd string) (store, error) {
	dir, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return store{}, err
	}
	name := fmt.Sprintf("%x.json", sha256.Sum256([]byte(dir)))
	return store{dir, filepath.Join(root, name)}, nil
}

func (s store) load() ([]note, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var book notebook
	if err := json.Unmarshal(raw, &book); err != nil {
		return nil, fmt.Errorf("read %s: %w", s.path, err)
	}
	if book.Directory != s.dir {
		return nil, errors.New("notebook directory mismatch")
	}
	slices.SortStableFunc(book.Notes, func(a, b note) int { return b.Created.Compare(a.Created) })
	return book.Notes, nil
}

// A zero creation time inserts a note. A nil replacement deletes one.
// Re-read under the lock so two panes can safely work on different notes.
func (s store) change(original note, replacement *string) ([]note, error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	notes, err := s.load()
	if err != nil {
		return nil, err
	}

	if original.Created.IsZero() {
		if replacement == nil {
			return nil, errors.New("no note selected")
		}
		notes = slices.Insert(notes, 0, note{time.Now().UTC(), *replacement})
	} else {
		i := slices.Index(notes, original)
		if i < 0 {
			return nil, errors.New("Note changed elsewhere. Copy your edits and reload with r.")
		}
		if replacement == nil {
			notes = slices.Delete(notes, i, i+1)
		} else {
			notes[i].Text = *replacement
		}
	}

	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".notes-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	encoder := json.NewEncoder(tmp)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(notebook{s.dir, notes})
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err = os.Rename(tmp.Name(), s.path); err != nil {
		return nil, err
	}
	return notes, nil
}
