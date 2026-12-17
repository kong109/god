package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestPaneFilterUsesRestoredOriginBeforeRefresh(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_DATA_HOME", root)
	t.Setenv("REX_BLOCK", "block:dashboard")
	t.Setenv("GOD_ORIGIN", "block:neighbor")
	before := cfg
	cfg.Rex = filepath.Join(root, "offline")
	t.Cleanup(func() { cfg = before })
	neighbor := fixture("claude", "neighbor", "p", "")
	neighbor.AtPlace.Block = "block:neighbor"
	d := homeView(neighbor)
	d.here = neighbor.AtPlace
	if err := recordOrigin([]string{"block:dashboard", "block:here"}); err != nil {
		t.Fatal(err)
	}
	typeKeys(d, "p")
	if d.current().ID != "" || len(d.agents) != 0 || d.here.Block != "block:here" {
		t.Fatalf("restored pane shows %q from %q", d.current().Harness, d.here.Block)
	}
	p := fixture("codex", "here", "new", "")
	p.AtPlace.Block = "block:here"
	d.data.Entries = append(d.data.Entries, p)
	d.rebuild()
	if d.current().ID != p.ID {
		t.Fatal("did not pick up the current conversation")
	}
	if err := recordOrigin([]string{"block:dashboard", "block:neighbor"}); err != nil {
		t.Fatal(err)
	}
	typeKeys(d, "n")
	if d.draft.NoteAgent != "claude" || d.draft.AtPlace.Block != "block:neighbor" {
		t.Fatal("note attached to the wrong pane")
	}
}

func TestEmptyPaneNamesRunningAgent(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(80, 24)
	d := homeView()
	d.reset(paneScope)
	d.Draw(s)
	if !strings.Contains(helpText(s), "No captured prompts") {
		t.Fatal("missing empty state")
	}
	d.setOrigin(location{}, foregroundProcess{Name: "codex.exe"})
	d.Draw(s)
	if !strings.Contains(helpText(s), "Codex is running here") || len(d.agents) > 0 {
		t.Fatal("must identify foreground agent without inventing a conversation")
	}
}
