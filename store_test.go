package main

import (
	"os"
	"path/filepath"
	"testing"
)

func testStore(t *testing.T, root, cwd string) store {
	t.Helper()
	db, err := openStore(root, cwd)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDirectoryIsolation(t *testing.T) {
	root, cwd := t.TempDir(), t.TempDir()
	db := testStore(t, root, cwd)
	text := "remember this\n日本語"
	if _, err := db.change(note{}, &text); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(cwd); err != nil || len(files) != 0 {
		t.Fatalf("project contents: %v, %v", files, err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(cwd, alias); err != nil {
		t.Fatal(err)
	}
	got, err := testStore(t, root, alias).load()
	if err != nil || len(got) != 1 || got[0].Text != text {
		t.Fatalf("reopen: %v, %v", got, err)
	}
	child := filepath.Join(cwd, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	got, err = testStore(t, root, child).load()
	if err != nil || len(got) != 0 {
		t.Fatalf("child: %v, %v", got, err)
	}
}

func TestMultiplePanes(t *testing.T) {
	db := testStore(t, t.TempDir(), t.TempDir())
	a, b, c := "first", "second", "edited"
	first, err := db.change(note{}, &a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.change(note{}, &b); err != nil {
		t.Fatal(err)
	}
	changed, err := db.change(first[0], &c)
	if err != nil || len(changed) != 2 || changed[0].Text != b || changed[1].Text != c {
		t.Fatalf("edit: %v, %v", changed, err)
	}
	for _, stale := range []*string{&a, nil} {
		if _, err := db.change(first[0], stale); err == nil {
			t.Fatal("stale change accepted")
		}
	}
	got, err := db.load()
	if err != nil || len(got) != 2 || got[1].Text != c {
		t.Fatalf("reopen: %v, %v", got, err)
	}
}

func TestInvalidDataSurvivesSave(t *testing.T) {
	db := testStore(t, t.TempDir(), t.TempDir())
	if err := os.WriteFile(db.path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	text := "new note"
	if _, err := db.change(note{}, &text); err == nil {
		t.Fatal("expected read error")
	}
	if got, err := os.ReadFile(db.path); err != nil || string(got) != "{" {
		t.Fatal("invalid notebook overwritten")
	}
}
