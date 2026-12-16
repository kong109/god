package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func fixture(h, thread, id, parent string) entry {
	return entry{ID: id, Parent: parent, Thread: thread, Harness: h, Text: "fixture " + id, AtPlace: location{Host: "home", Block: "block:a"}}
}

func TestIgnoreTree(t *testing.T) {
	root := fixture("codex", "work", "a", "")
	next := fixture("codex", "work", "b", "")
	next.AtPlace.Block = "block:other"
	unrelated := fixture("codex", "another", "u", "")
	otherHarness := fixture("agy", "work", "h", "")
	remote := fixture("pi", "worker", "c", "a")
	remote.AtPlace.Host = "workstation"
	childFollowup := remote
	childFollowup.ID = "d"
	childFollowup.Parent = ""
	note := fixture("", "", "note", "c")
	standalone := fixture("", "", "unattached", "")
	grandchild := fixture("omp", "more", "g", "d")
	j := journal{Entries: []entry{unrelated, next, root, grandchild, standalone, otherHarness}}
	k := journal{Entries: []entry{note, childFollowup, remote}}
	id := root.actor().Key
	first, n := j.applyIgnore(id, true, nil)
	if n != 2 {
		t.Fatal("wrong root scope", n)
	}
	second, n := k.applyIgnore(id, true, first)
	if n != 3 || len(k.Entries) != 0 {
		t.Fatal("missed delegated conversation or annotation")
	}
	_, n = j.applyIgnore(id, true, second)
	if n != 1 || len(j.Entries) != 3 || j.find("u") == nil || j.find("unattached") == nil || j.find("h") == nil {
		t.Fatal("incorrect transitive deletion")
	}
	raw, _ := json.Marshal(j.Ignored)
	if strings.Contains(string(raw), "work") {
		t.Fatal("ignore persisted private thread identifier")
	}
	if j.receive(next, "") != "" || k.receive(childFollowup, "") != "" {
		t.Fatal("recaptured ignored prompt")
	}
	if j.receive(fixture("codex", "nested", "new", ""), "work") != "" || j.receive(fixture("codex", "nested", "new2", ""), "") != "" {
		t.Fatal("new native child was not suppressed")
	}
	if _, n = j.applyIgnore(id, true, nil); n != 0 {
		t.Fatal("repeat on removed extra entries")
	}
	j.applyIgnore(id, false, nil)
	if j.find(root.ID) != nil || j.receive(root, "") == "" {
		t.Fatal("off should resume capture without undoing deletion")
	}
}

func TestIgnoreToggleAndNoResurrection(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("CODEX_THREAD_ID", "")
	t.Setenv("GOD_ORIGIN", "")
	t.Setenv("REX_BLOCK", "block:a")
	before := cfg
	cfg = settings{Local: peer{ID: "home", Name: "this"}}
	defer func() { cfg = before }()
	if ignore(nil) == nil {
		t.Fatal("ignored an unidentified conversation")
	}
	e := fixture("pi", "one", "id", "")
	e.SummaryState = "pending"
	if err := updateBook(func(j *journal) error { j.receive(e, ""); return nil }); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"status"}, {"on"}} {
		if err := ignore(args); err != nil {
			t.Fatal(err)
		}
		j, err := loadBook()
		if err != nil || !j.ignored(e.actor().Key) || len(j.Entries) != 0 {
			t.Fatal("lost ignore state", err)
		}
	}
	if err := saveSummary(e, "Delayed text", false); err != nil {
		t.Fatal(err)
	}
	if err := ignore(nil); err != nil {
		t.Fatal(err)
	}
	j, err := loadBook()
	if err != nil || j.ignored(e.actor().Key) || len(j.Entries) > 0 {
		t.Fatal("resurrected deleted entry", err)
	}
	e.Text = "/god ignore status"
	if j.receive(e, "") != "" {
		t.Fatal("stored control command")
	}
	e.Text = "Explain /god ignore"
	if j.receive(e, "") == "" {
		t.Fatal("filtered an ordinary prompt")
	}
}

func TestIgnoreDoesNotDiscardIndependentRules(t *testing.T) {
	root := fixture("codex", "a", "one", "")
	child := fixture("pi", "b", "two", "one")
	j := journal{Entries: []entry{root, child}}
	j.applyIgnore(root.actor().Key, true, nil)
	j.applyIgnore(child.actor().Key, true, nil)
	j.applyIgnore(root.actor().Key, false, nil)
	if !j.ignored(child.actor().Key) || j.ignored(root.actor().Key) {
		t.Fatal("independent rule lost")
	}
}
