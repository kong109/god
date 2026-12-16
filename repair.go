package main

import (
	"errors"
	"fmt"
)

type repairs struct {
	linked, agent, system, unknown int
}

// Only revisit untouched captures. A manual correction, even to "me" or
// "unknown", must survive subsequent runs. Never rewrite prompt content.
func (j *journal) repairSenders() repairs {
	var counts repairs
	for i := range j.Entries {
		e := &j.Entries[i]
		if e.Harness == "" || e.Revision != 0 || e.Parent != "" || (e.Sender != "" && e.Sender != "?") {
			continue
		}
		next := *e
		if next.Harness == "claude" {
			if sender := claudeSender(next.Text); sender != "" {
				next.Sender = sender
			}
		}
		next.launch = paneOrigin(next)
		// Active panes describe the present, not who occupied them at launch.
		history := journal{Entries: j.Entries[:i]}
		history.linkLaunch(&next)
		if next.Sender == e.Sender && next.Parent == "" {
			continue
		}
		e.Sender, e.Parent = next.Sender, next.Parent
		e.Revision++
		switch {
		case e.Parent != "":
			counts.linked++
		case e.Sender == "system":
			counts.system++
		case e.Sender == "?":
			counts.unknown++
		default:
			counts.agent++
		}
	}
	return counts
}

func repairSenders(args []string) error {
	var counts repairs
	label := "Preview"
	switch {
	case len(args) == 0:
		j, err := loadBook()
		if err != nil {
			return err
		}
		counts = j.repairSenders()
	case len(args) == 1 && args[0] == "--apply":
		if err := updateBook(func(j *journal) error {
			counts = j.repairSenders()
			return nil
		}); err != nil {
			return err
		}
		label = "Updated"
	default:
		return errors.New("usage: god-notes repair-senders [--apply]")
	}
	fmt.Printf("%s  %d linked, %d agent, %d system, %d unknown\n", label, counts.linked, counts.agent, counts.system, counts.unknown)
	return nil
}
