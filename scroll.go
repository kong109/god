package main

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// Keep physical row numbers. Both the terminal and the harness can wrap a
// prompt, even in the middle of a word. Never search for the summary.
func compactPrompt(text string) string {
	return strings.Join(strings.Fields(text), "")
}

func promptRow(rows []string, target string, requireMarker bool) int {
	if target == "" {
		return -1
	}
	found := -1
	for i, line := range rows {
		line = strings.TrimSpace(line)
		text := strings.TrimLeft(line, "›❯>❱»┃│ ")
		marked := text != line
		if text == "" || (!marked && (requireMarker || len(target) < 16)) {
			continue
		}
		part := compactPrompt(text)
		if part == "" || !strings.HasPrefix(target, part) {
			continue
		}
		rest := target[len(part):]
		for k := i + 1; rest != "" && k < len(rows); k++ {
			next := compactPrompt(strings.TrimLeft(rows[k], " │┃"))
			if !strings.HasPrefix(rest, next) {
				break
			}
			rest = rest[len(next):]
		}
		if rest != "" {
			continue
		}
		if found != -1 {
			return -1
		}
		found = i
	}
	return found
}

// Only inspect the selected block on its owning host. Do not retain screen
// contents in the journal, send them over dashboard RPC, or print them.
func captureRows(to location) ([]string, error) {
	var buf string
	err := rex(&buf, "capture", "-s", to.Session, "-b", to.Block)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(buf, "\n"), "\n"), nil
}

func screenMode(to location) string {
	var m struct{ Screen string }
	if rex(&m, "block", "call", "-s", to.Session, "-b", to.Block, "modes", "{}") != nil {
		return ""
	}
	return m.Screen
}

func scrollHistory(to location, client, target string) bool {
	rows, err := captureRows(to)
	if err != nil {
		return false
	}
	row := promptRow(rows, target, false)
	if row < 0 || screenMode(to) != "primary" {
		return false
	}
	args := []string{"-C", client, "do", "-s", to.Session, "-b", to.Block}
	if rex(nil, append(args, "client.scroll.top")...) != nil {
		return false
	}
	// Leave two rows of context above the prompt.
	return row <= 2 || rex(nil, append(args, "client.scroll.lines", "count="+strconv.Itoa(row-2))...) == nil
}

func (j *journal) scrollPrompt(e entry, to location, client string) bool {
	// Jumping from an annotation can use the prompt it annotates.
	for depth := 0; e.Harness == "" && depth < len(j.Entries); depth++ {
		p := j.find(e.Parent)
		if p == nil || p.pane() != to.Block || p.AtPlace.Host != to.Host {
			return false
		}
		e = *p
	}
	if e.Harness == "" || e.Sender == "system" || e.pane() != to.Block || e.AtPlace.Host != to.Host {
		return false
	}
	target := compactPrompt(e.Text)
	if target == "" {
		return false
	}
	switch screenMode(to) {
	case "primary":
		return scrollHistory(to, client, target)
	case "alternate":
		// Only page a known conversation. A reused pane may now contain a
		// shell, a different thread or an unrelated full-screen program.
		if (e.Harness != "codex" && e.Harness != "claude") || e.Thread == "" || j.Active[to.Block] != e.actor() {
			return false
		}
		for _, other := range j.Entries {
			if other.ID != e.ID && e.sameThread(other) && compactPrompt(other.Text) == target {
				return false
			}
		}
		return j.pageTranscript(to, e, target)
	}
	return false
}

// Exclude the input box so a draft cannot count as a submitted prompt.
func transcriptRows(rows []string, harness string) []string {
	marker := "›"
	if harness == "claude" {
		marker = "❯"
	}
	for i := len(rows) - 1; i >= max(0, len(rows)-7); i-- {
		if strings.HasPrefix(strings.TrimSpace(rows[i]), marker) {
			return rows[:i]
		}
	}
	return nil
}

// When the user jumps again while reading history, a visible prompt can
// identify which way to page. Otherwise start by looking back from the tail.
func (j *journal) pageDirection(rows []string, e entry) string {
	for _, other := range j.Entries {
		if other.ID != e.ID && other.sameThread(e) && promptRow(rows, compactPrompt(other.Text), true) >= 0 {
			if other.At.Before(e.At) {
				return "pagedown"
			}
			break
		}
	}
	return "pageup"
}

// The alternate screen belongs to the agent. Recheck its foreground process
// and chat UI on each step. Never type a search term or submit a prompt.
func (j *journal) pageTranscript(to location, e entry, target string) bool {
	capture := func() []string {
		rows, err := captureRows(to)
		if err != nil {
			return nil
		}
		return transcriptRows(rows, e.Harness)
	}
	rows := capture()
	if len(rows) == 0 {
		return false
	}
	if promptRow(rows, target, true) >= 0 {
		return true
	}
	direction := j.pageDirection(rows, e)
	page := func(key string) []string {
		if screenMode(to) != "alternate" {
			return nil
		}
		proc, err := foreground(to.Block)
		if err != nil || strings.TrimSuffix(strings.ToLower(proc.Name), ".exe") != e.Harness {
			return nil
		}
		if rex(nil, "send-key", "-s", to.Session, "-b", to.Block, key) != nil {
			return nil
		}
		time.Sleep(45 * time.Millisecond)
		return capture()
	}
	return seekPrompt(rows, target, direction, page)
}

func seekPrompt(rows []string, target, direction string, page func(string) []string) bool {
	reverse := "pagedown"
	if direction == "pagedown" {
		reverse = "pageup"
	}
	// Leave time in the Rex action timeout for the return trip on a miss.
	deadline := time.Now().Add(2500 * time.Millisecond)
	steps := 0
	for steps < 24 && time.Now().Before(deadline) {
		next := page(direction)
		if len(next) == 0 {
			return false
		}
		if slices.Equal(rows, next) {
			break
		}
		rows = next
		steps++
		if promptRow(rows, target, true) >= 0 {
			return true
		}
	}
	for ; steps > 0; steps-- {
		next := page(reverse)
		if len(next) == 0 || slices.Equal(rows, next) {
			break
		}
		rows = next
	}
	return false
}
