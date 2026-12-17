package main

import (
	"slices"
	"testing"
	"time"
)

func TestMineKeepsFollowupsUnderDelegatedConversation(t *testing.T) {
	p := fixture("codex", "root", "p", "")
	c := fixture("agy", "child", "c", p.ID)
	c.Sender = p.Harness
	c.AtPlace.Block = "block:c"
	c.At = time.Now().Add(-time.Minute)
	next := c
	next.ID, next.Sender, next.Parent, next.At = "again", "", "", time.Now()
	next.AtPlace.Tab = "new"
	note := entry{ID: "n", Thread: c.Thread, NoteAgent: c.Harness, AtPlace: next.AtPlace}
	attached := entry{ID: "m", Parent: next.ID, AtPlace: next.AtPlace}
	d := homeView(attached, note, next, c, p)
	if len(d.agents) != 1 || d.current().ID != p.ID {
		t.Fatalf("Mine promoted a delegated conversation after a follow-up: %d roots", len(d.agents))
	}
	if len(d.menus[0].contacts) != 1 {
		t.Fatal("lost the delegated conversation")
	}
	g := d.menus[0].contacts[0]
	if !slices.Equal(g.prompts, []entry{next, c}) || !slices.Equal(g.notes, []entry{attached, note}) {
		t.Fatal("missing child entries")
	}
	d.here = next.AtPlace
	d.reset(tabScope)
	if len(d.agents) != 0 {
		t.Fatal("tab filter lost the conversation origin")
	}
	d.reset(paneScope)
	if !d.incoming || len(d.agents) != 1 {
		t.Fatal("pane should show Incoming")
	}
	d.reset(globalScope)
	typeKeys(d, "a")
	if len(d.agents) != 2 {
		t.Fatal("All inputs should include the child")
	}
}

func TestMineKeepsPersonalConversationWithLaterHandoffs(t *testing.T) {
	start := fixture("claude", "mine", "start", "")
	reply := start
	reply.ID, reply.Sender, reply.Parent = "reply", "codex", "remote"
	sys := start
	sys.ID, sys.Sender = "system", "system"
	later := start
	later.ID = "later"
	other := start
	other.ID, other.AtPlace.Host, other.Sender = "different", "remote", "pi"
	d := homeView(later, reply, other, start, sys)
	if len(d.agents) != 1 || !slices.Equal(d.agents[0].prompts, []entry{later, start}) {
		t.Fatal("incoming message or earlier system notification hid a personal conversation")
	}
}

const autoBrief = "Read and follow the instructions in .lane/brief-20261216T182233123Z-1-0123456789abcdef.md."
const autoWorker = "Read /tmp/skills/poteto-mode/worker.md before anything else.\nRead /tmp/example/supervisor.md now."

func TestGeneratedStartsAreNotPersonal(t *testing.T) {
	for _, text := range []string{autoBrief, autoWorker, `Read C:\tools\poteto-mode\worker.md before anything else.`} {
		e, _ := decodePrompt("codex", map[string]any{"prompt": text, "session_id": "worker", "hook_event_name": "UserPromptSubmit"}, location{Host: "work", Block: "block:w"})
		if e.Sender != "?" || e.Parent != "" {
			t.Errorf("missing unverified launch classification for %q", text)
		}
		later := e
		later.ID, later.Text, later.Sender = "later", "Please continue", ""
		d := homeView(later, e)
		if len(d.agents) != 0 {
			t.Error("followup promoted automated worker")
		}
		typeKeys(d, "a")
		if len(d.agents) != 1 || len(d.agents[0].prompts) != 2 {
			t.Error("lost automated worker in All inputs")
		}
		e.Sender = ""
		e.Revision = 1
		d = homeView(later, e)
		if len(d.agents) != 1 {
			t.Error("ignored manual correction")
		}
	}
	for _, text := range []string{"Read and follow the instructions in notes.md.", "Read and follow the instructions in .lane/brief-example.md.", "Explain " + autoBrief, autoBrief + " Why?", "Read /tmp/worker.md before anything else.", "You are the team lead, review this."} {
		e, _ := decodePrompt("claude", map[string]any{"prompt": text, "hook_event_name": "UserPromptSubmit"}, location{})
		if e.Sender != "" {
			t.Errorf("personal request misclassified %q", text)
		}
	}
}

func TestMineRecognizesHistoricalLaunchWithoutRewritingIt(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	old := entry{ID: "worker", Harness: "codex", Thread: "original", Text: autoBrief}
	manual := old
	manual.ID, manual.Thread, manual.Revision = "manual", "corrected", 1
	explicit := old
	explicit.ID, explicit.Thread, explicit.Sender, explicit.Parent = "explicit", "known", "pi", "source"
	initial := []entry{old, manual, explicit}
	if err := updateBook(func(j *journal) error { j.Entries = initial; return nil }); err != nil {
		t.Fatal(err)
	}
	s, err := snapshotHere()
	if err != nil {
		t.Fatal(err)
	}
	if s.Entries[0].Sender != "?" || s.Entries[1] != manual || s.Entries[2] != explicit {
		t.Fatal("existing launch, correction or handoff misclassified")
	}
	d := homeView(s.Entries...)
	if len(d.agents) != 1 || d.current().ID != manual.ID {
		t.Fatal("wrong personal conversations after reading older entries")
	}
	j, err := loadBook()
	if err != nil || !slices.Equal(j.Entries, initial) {
		t.Fatal("viewing old launches rewrote the journal", err)
	}
	if got := j.repairSenders(); got != (repairs{unknown: 1}) || j.repairSenders() != (repairs{}) {
		t.Fatal("repair and preview disagreed", got)
	}
}

func TestLaterAgentMessageDoesNotChangePersonalOpener(t *testing.T) {
	p := fixture("claude", "mine", "mine", "")
	follow := p
	follow.ID, follow.Text, follow.Sender = "new", "agent input", "codex"
	d := homeView(follow, p)
	if len(d.agents) != 1 || d.current().ID != p.ID {
		t.Fatal("lost personal conversation")
	}
}
