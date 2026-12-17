package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "hook" {
		// A broken integration must never block a harness submission or print its contents.
		defer func() { recover() }()
		if len(args) == 2 && readSettings() == nil {
			_ = record(args[1], os.Stdin)
		}
		return
	}
	if err := run(args); err != nil {
		fmt.Fprintln(os.Stderr, "god-notes:", err)
		os.Exit(1)
	}
}

const usage = `god-notes                      Open the dashboard in Rex
god-notes directory            Open the original directory notebook
god-notes here                 List prompt IDs in the invoking pane
god-notes send ID HOST BLOCK   Read the prompt from stdin and submit via Rex
god-notes complete|reopen ID [HOST]
god-notes ignore [on|off|status]   Toggle capture exclusion for this agent tree
god-notes auth [status|login|device]   Manage this host's Codex login
god-notes config [--summaries=true|false] [--model NAME] [--effort LEVEL] [--min-chars N]
god-notes summaries retry|backfill    Retry failed or summarize all unsummarized prompts
god-notes pause|unpause        Turn local prompt capture off or on
god-notes repair-senders [--apply]    Preview or apply sender corrections on this host
god-notes doctor               Check the enrolled hosts
god-notes install              Install the Rex action and independent adapters
god-notes install-remote [--dry-run] [--back LABEL] [--source DIR] HOST...
                               List targets with no arguments. Use --all for all Rex hosts`

func run(args []string) error {
	if err := readSettings(); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	switch cmd {
	case "auth":
		return auth(args)
	case "config":
		return configure(args)
	case "summary-worker":
		return summaryWorker()
	case "summaries":
		if len(args) != 1 || (args[0] != "retry" && args[0] != "backfill") {
			return errors.New(usage)
		}
		return queueSummaries(args[0] == "backfill")
	case "ignore":
		return ignore(args)
	case "install":
		if len(args) != 0 {
			return errors.New("use god-notes install-remote HOST for remote accounts")
		}
		if godSource(cwd) {
			cfg.Source = cwd
		}
		if err := install(); err != nil {
			return err
		}
		fmt.Println("To set up other Rex hosts, run god-notes install-remote")
		return nil
	case "install-remote":
		return installRemote(args)
	case "__receive-install":
		return receiveInstall(args)
	case "origin":
		return recordOrigin(args)
	case "rpc":
		var q request
		if err = json.NewDecoder(os.Stdin).Decode(&q); err != nil {
			return err
		}
		r, err := handle(q)
		if err != nil {
			r.Error = err.Error()
		}
		return json.NewEncoder(os.Stdout).Encode(r)
	case "repair-senders":
		return repairSenders(args)
	case "doctor":
		var failed bool
		for _, p := range append([]peer{cfg.Local}, cfg.Peers...) {
			_, err := call(p.ID, request{Op: "ping"})
			if err != nil {
				fmt.Println(p.Name, err)
				failed = true
			} else {
				fmt.Println(p.Name, "ok")
			}
		}
		if failed {
			return errors.New("some hosts unavailable")
		}
		return nil
	case "send":
		return deliver(args)
	case "here":
		j, err := loadBook()
		if err != nil {
			return err
		}
		for i := len(j.Entries) - 1; i >= 0; i-- {
			e := j.Entries[i]
			if e.pane() == actualBlock() && e.Harness != "" {
				fmt.Printf("%s %s %s complete=%v\n", e.ID, e.Harness, e.At.Local().Format("2006-01-02 15:04:05"), e.Complete)
			}
		}
		return nil
	case "pause", "unpause":
		return updateBook(func(j *journal) error { j.Paused = cmd == "pause"; return nil })
	case "complete", "reopen":
		if len(args) < 1 || len(args) > 2 {
			return errors.New(usage)
		}
		host := ""
		if len(args) > 1 {
			host = args[1]
		}
		r, err := call(host, request{Op: "read"})
		if err != nil {
			return err
		}
		e, ok := r.Data.get(args[0])
		if !ok {
			return errors.New("unknown entry")
		}
		e.Complete = cmd == "complete"
		_, err = call(host, request{Op: "edit", Entry: e})
		return err
	case "", "directory":
		if cmd == "" && strings.HasPrefix(actualBlock(), "block:") && cfg.Local.ID != "" {
			return dashboard()
		}
		db, err := openStore(rootDir(), filepath.Clean(cwd))
		if err != nil {
			return err
		}
		ui, err := newUI(db)
		if err != nil {
			return err
		}
		return ui.app.Run()
	case "help", "-h", "--help":
		fmt.Println(usage)
		return nil
	default:
		return errors.New(usage)
	}
}
