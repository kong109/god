package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

var icons = map[string]string{"codex": "⬡", "claude": "✳", "agy": "⋂", "opencode": "▣", "pi": "π", "omp": "⌥", "?": "?"}

func field(v map[string]any, keys ...string) string {
	for _, key := range keys {
		if s, ok := v[key].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// Claude delivers internal messages through the same hook as keyboard input.
func claudeSender(text string) string {
	text = strings.TrimSpace(text)
	switch {
	case strings.HasPrefix(text, `<agent-message from="`) && strings.HasSuffix(text, "</agent-message>"),
		strings.HasPrefix(text, `<teammate-message teammate_id="`) && strings.HasSuffix(text, "</teammate-message>"):
		return "claude"
	case strings.HasPrefix(text, "<task-notification>") && strings.HasSuffix(text, "</task-notification>") &&
		strings.Contains(text, "<task-id>") && strings.Contains(text, "<status>") && strings.Contains(text, "<summary>"):
		return "system"
	}
	return ""
}

func decodePrompt(h string, v map[string]any, loc location) (entry, string) {
	if v["isMeta"] == true || v["synthetic"] == true {
		return entry{}, ""
	}
	if n, _ := v["invocationNum"].(float64); h == "agy" && n > 0 {
		return entry{}, ""
	}
	prompt := field(v, "prompt", "lastUserInput", "userPrompt", "user_prompt", "message")
	if strings.TrimSpace(prompt) == "" {
		return entry{}, ""
	}
	if wd := field(v, "cwd", "workspaceRoot"); filepath.IsAbs(wd) {
		loc.Dir = wd
	}
	thread := field(v, "session_id", "sessionID", "sessionId", "conversationId", "conversation_id")
	parent := field(v, "parent_session_id", "parentID", "parentSessionId")
	if root := field(v, "rootConversationId"); h == "agy" && parent == "" && root != thread {
		parent = root
	}
	id := uid()
	if msg := field(v, "message_id", "messageID", "turn_id"); msg != "" {
		id = digest(strings.Join([]string{loc.Host, h, thread, msg}, "\x00"))[:32]
	}
	e := entry{ID: id, At: time.Now().UTC(), AtPlace: loc, Harness: h, Thread: thread, Text: prompt}
	source := field(v, "source")
	if parent != "" || field(v, "agent_id", "agentId") != "" || v["isSidechain"] == true {
		e.Sender = h
	} else if (source != "" && source != "interactive" && source != "user" && source != "human" && source != "tui") || (source == "" && field(v, "hook_event_name") != "UserPromptSubmit" && h != "agy") {
		e.Sender = "?"
	}
	if parent == "" && (e.Sender == "" || e.Sender == "?") {
		if h == "claude" {
			if sender := claudeSender(prompt); sender != "" {
				e.Sender = sender
			}
		}
		e.launch = paneOrigin(e)
	}
	return e, parent
}
func record(h string, input io.Reader) error {
	if os.Getenv("GOD_SUMMARIZER") != "" || icons[h] == "" || h == "?" || os.Getenv("REX_BLOCK") == "" {
		return nil
	}
	var v map[string]any
	if err := json.NewDecoder(io.LimitReader(input, 16<<20)).Decode(&v); err != nil {
		return err
	}
	loc, err := origin(os.Getenv("REX_BLOCK"))
	if err != nil {
		return err
	}
	e, parent := decodePrompt(h, v, loc)
	if e.ID == "" {
		return nil
	}
	if p, err := readPreferences(); err == nil && p.Summaries && utf8.RuneCountInString(e.Text) >= p.MinChars {
		e.SummaryState = "pending"
	}
	var id string
	err = updateBook(func(j *journal) error { id = j.receive(e, parent); return nil })
	if err == nil && id != "" && e.SummaryState == "pending" {
		startWorker()
	}
	return err
}

func deliver(args []string) error {
	if len(args) != 3 {
		return errors.New("usage: god-notes send PARENT_ID HOST BLOCK_ID < prompt")
	}
	j, err := loadBook()
	if err != nil {
		return err
	}
	from := j.find(args[0])
	if from == nil || from.Harness == "" || from.pane() != actualBlock() {
		return errors.New("use a prompt ID from this pane (god-notes here)")
	}
	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	r, err := call(args[1], request{Op: "deliver", Text: string(b), Pending: pending{Block: args[2], Parent: from.ID, Sender: from.Harness}})
	if err == nil {
		println("Submitted to Rex. Tracking ID " + r.ID)
	}
	return err
}
