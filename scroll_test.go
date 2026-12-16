package main

import (
	"slices"
	"testing"
	"time"
)

func TestPromptRow(t *testing.T) {
	rows := []string{"heading", "", "› A prompt across", "  multiple sc", "reen rows", "output", "❯ hello", "› repeat", "› repeat", "› 未完了"}
	for _, tc := range []struct {
		text string
		want int
	}{
		{"A prompt across\nmultiple screen rows", 2},
		{"hello", 6}, {"repeat", -1}, {"a summary", -1}, {"未完了", 9},
		{"A prompt across", 2}, {"output", -1}, {"", -1},
	} {
		if got := promptRow(rows, compactPrompt(tc.text), true); got != tc.want {
			t.Errorf("%q found at %d, want %d", tc.text, got, tc.want)
		}
	}
	if got := promptRow([]string{"plain unmarked history"}, compactPrompt("plain unmarked history"), false); got != 0 {
		t.Fatal("missed plain history")
	}
}

func TestPageTranscriptNavigation(t *testing.T) {
	e := fixture("codex", "chat", "earlier", "")
	later := fixture("codex", "chat", "later", "")
	later.At = e.At.Add(time.Minute)
	j := journal{Entries: []entry{e, later}}
	frames := [][]string{{"› " + e.Text}, {"more output"}, {"› " + later.Text}}
	for _, tc := range []struct {
		start, end int
		target     entry
		found      bool
	}{
		{2, 0, e, true}, {0, 2, later, true}, {2, 2, fixture("codex", "chat", "absent", ""), false},
	} {
		at := tc.start
		page := func(key string) []string {
			switch key {
			case "pageup":
				at = max(0, at-1)
			case "pagedown":
				at = min(len(frames)-1, at+1)
			default:
				t.Fatalf("unexpected keystroke %q", key)
			}
			return frames[at]
		}
		direction := j.pageDirection(frames[at], tc.target)
		found := seekPrompt(frames[at], compactPrompt(tc.target.Text), direction, page)
		if found != tc.found || at != tc.end {
			t.Fatalf("found=%v, ended on frame %d", found, at)
		}
	}
}

func TestTranscriptRequiresChatAndExcludesComposer(t *testing.T) {
	for _, h := range []string{"claude", "codex"} {
		marker := map[string]string{"claude": "❯", "codex": "›"}[h]
		rows := []string{marker + " submitted", "reply", marker + " draft", "status"}
		if got := transcriptRows(rows, h); !slices.Equal(got, rows[:2]) {
			t.Fatal("included a draft")
		}
		if got := transcriptRows([]string{"other program"}, h); got != nil {
			t.Fatal("accepted unknown screen")
		}
	}
	steps := 0
	if seekPrompt([]string{"start"}, "target", "pageup", func(key string) []string { steps++; return nil }) || steps != 1 {
		t.Fatal("continued after losing the chat UI")
	}
}
