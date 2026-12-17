package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func helpText(screen tcell.Screen) string {
	w, h := screen.Size()
	var out strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			ch, _, _, _ := screen.GetContent(x, y)
			out.WriteRune(ch)
		}
		out.WriteByte('\n')
	}
	return out.String()
}
func TestHelpFollowsViewAndPreservesSelection(t *testing.T) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	d := homeView(fixture("codex", "one", "p", ""), fixture("claude", "two", "q", ""))
	d.data.Missing = map[string]bool{"q": true}
	typeKeys(d, "j")
	for _, tc := range []struct {
		keys    string
		section int
		title   string
	}{
		{"", helpResume, "PICK UP WHERE YOU LEFT OFF"},
		{"l", helpHistory, "FOLLOW A CONVERSATION"},
		{"x", helpCleanup, "REVIEW HISTORY"},
		{"v", helpOld, "DIRECTORY NOTES"},
	} {
		typeKeys(d, tc.keys)
		before, pos, focus, scope := d.current(), d.agentPos, d.focus, d.scope
		typeKeys(d, "?")
		s.SetSize(80, 24)
		d.Draw(s)
		text := helpText(s)
		if d.help.limit != 0 {
			t.Errorf("%s does not fit 80×24", tc.title)
		}
		for _, want := range []string{"Keyboard shortcuts", tc.title, "Tab section", "Esc close"} {
			if d.help.section != tc.section || !strings.Contains(text, want) {
				t.Fatalf("missing %s\n%s", want, text)
			}
		}
		s.SetSize(40, 9)
		d.Draw(s)
		special(d, tcell.KeyPgDn)
		d.Draw(s)
		if d.mode != showHelp || d.help.top == 0 {
			t.Fatal("small terminal cannot scroll help")
		}
		special(d, tcell.KeyTab)
		d.Draw(s)
		if d.help.section != (tc.section+1)%helpNotebook || d.help.top != 0 {
			t.Fatal("switch help section")
		}
		special(d, tcell.KeyEscape)
		if d.mode != browse || d.scope != scope || d.current() != before || d.agentPos != pos || d.focus != focus {
			t.Fatal("help changed the dashboard selection")
		}
	}
}
func TestNotebookHelp(t *testing.T) {
	u, err := newUI(testStore(t, t.TempDir(), t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	s := tcell.NewSimulationScreen("UTF-8")
	if err = s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(38, 7)
	question := tcell.NewEventKey(tcell.KeyRune, '?', 0)
	u.key(question)
	u.Draw(s)
	if u.mode != showHelp || !strings.Contains(helpText(s), "DIRECTORY NOTEBOOK") {
		t.Fatal(helpText(s))
	}
	u.key(question)
	if u.mode != browse {
		t.Fatal("help should close")
	}
	u.begin(true)
	if u.key(question) != question {
		t.Fatal("typing ? in notes must work")
	}
}
