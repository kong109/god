package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

type peer struct{ Name, ID, Route, Via string }
type settings struct {
	Local    peer
	Peers    []peer
	Rex      string
	Source   string `json:",omitempty"`
	Programs map[string]string
}

var cfg settings

func readSettings() error {
	err := readJSON(filepath.Join(rootDir(), "hosts.json"), &cfg)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
func (c settings) host(key string) (peer, error) {
	if key == "" || key == c.Local.ID || key == c.Local.Name {
		return c.Local, nil
	}
	for _, p := range c.Peers {
		if p.Name == key || p.ID == key {
			return p, nil
		}
	}
	return peer{}, errors.New("host is not enrolled")
}

func rexCall(route string, input []byte, result any, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return rexContext(ctx, route, input, result, args...)
}
func rexContext(ctx context.Context, route string, input []byte, result any, args ...string) error {
	path := cfg.Rex
	if path == "" {
		path = "rex"
	}
	if route != "" {
		args = append([]string{"-S", route, "--autostart=false"}, args...)
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = bytes.NewReader(input)
	b, err := cmd.Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok && len(e.Stderr) > 0 {
			return fmt.Errorf("Rex %s", strings.Split(string(e.Stderr), "\n")[0])
		}
		return err
	}
	if result == nil {
		return nil
	}
	if text, ok := result.(*string); ok {
		*text = string(b)
		return nil
	}
	return json.Unmarshal(b, result)
}
func rex(out any, args ...string) error { return rexCall("", nil, out, args...) }
func api(method string, args any, out any) error {
	data, err := json.Marshal(args)
	if err != nil {
		return err
	}
	return rexCall("", data, out, "api", "call", method, "-")
}
func resolve(ids []string) (map[string]location, error) {
	found, _, err := lookupBlocks(ids)
	return found, err
}

// Only an explicit not_found for a valid query is evidence for deletion.
// Ambiguous, invalid and omitted results are not proof that a block is gone.
type blockResult struct {
	Query, Status, Reason string
	Target                location
}

func lookupBlocks(ids []string) (map[string]location, map[string]bool, error) {
	found := map[string]location{}
	absent := map[string]bool{}
	for len(ids) > 0 {
		n := min(len(ids), 64)
		var reply struct{ Results []blockResult }
		err := api("target.resolve", map[string]any{"kinds": []string{"block"}, "queries": ids[:n]}, &reply)
		if err != nil {
			return nil, nil, err
		}
		for _, r := range reply.Results {
			if r.Status == "resolved" && r.Target.Tab != "" {
				r.Target.Host = cfg.Local.ID
				found[r.Target.Block] = r.Target
			} else if r.Status == "not_found" && r.Reason == "" && strings.HasPrefix(r.Query, "block:") && slices.Contains(ids[:n], r.Query) {
				absent[r.Query] = true
			}
		}
		ids = ids[n:]
	}
	for id := range found {
		delete(absent, id)
	}
	return found, absent, nil
}
func origin(block string) (location, error) {
	if block == "" {
		return location{}, errors.New("open a terminal inside Rex")
	}
	found, err := resolve([]string{block})
	if err != nil {
		return location{}, err
	}
	loc, ok := found[block]
	if !ok {
		return location{}, errors.New("the Rex pane is unavailable")
	}
	if loc.Host == "" {
		var info struct {
			Host string `json:"host_id"`
		}
		if err := rex(&info, "whoami", "--json"); err != nil {
			return location{}, err
		}
		loc.Host = info.Host
	}
	loc.Dir, _ = os.Getwd()
	return loc, nil
}
func actualBlock() string {
	block := os.Getenv("REX_BLOCK")
	if original := os.Getenv("GOD_ORIGIN"); original != "" {
		if data, err := os.ReadFile(originFile(block)); err == nil && strings.HasPrefix(string(data), "block:") {
			return string(data)
		}
		return original
	}
	return block
}
func originFile(block string) string { return filepath.Join(rootDir(), "origin-"+digest(block)) }
func recordOrigin(args []string) error {
	if len(args) != 2 || !strings.HasPrefix(args[0], "block:") || !strings.HasPrefix(args[1], "block:") {
		return errors.New("invalid origin")
	}
	// Each restore wakes the dashboard, even when the origin is unchanged.
	// Readers must see the old or new block ID, never a truncated file.
	return writeText(originFile(args[0]), args[1])
}
func clientLabel() string {
	var b struct{ Block struct{ Owner string } }
	var app struct {
		Clients []struct {
			ID   string `json:"client_id"`
			Info struct{ Label string }
		}
	}
	if rex(&b, "block", "inspect", os.Getenv("REX_BLOCK"), "--json") == nil && rex(&app, "client", "ls", "--json") == nil {
		for _, c := range app.Clients {
			if b.Block.Owner == c.ID {
				return c.Info.Label
			}
		}
	}
	return ""
}
func jump(to location, client string) error {
	if client == "" {
		return errors.New("could not identify the Rex client")
	}
	var result any
	if err := api("session.focus_block", map[string]string{"session_id": to.Session, "block_id": to.Block}, &result); err != nil {
		return err
	}
	return rex(nil, "-C", client, "do", "session.select", "session_id="+to.Session, "window_id="+to.Tab)
}

var safeThread = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,199}$`)

func resumeCommand(e entry) ([]string, error) {
	if !safeThread.MatchString(e.Thread) {
		return nil, errors.New("no exact conversation ID available")
	}
	harness := e.groupKey().harness
	bin := cfg.Programs[harness]
	if bin == "" {
		bin = harness
	}
	var args []string
	switch harness {
	case "codex":
		args = []string{"resume", e.Thread}
	case "agy":
		args = []string{"--conversation", e.Thread}
	case "claude", "omp":
		args = []string{"--resume", e.Thread}
	case "pi", "opencode":
		args = []string{"--session", e.Thread}
	default:
		return nil, errors.New("no resumable agent on this entry")
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(bin), ".cmd") {
		return append([]string{"cmd.exe", "/d", "/c", bin}, args...), nil
	}
	return append([]string{bin}, args...), nil
}

func recoverPane(e entry, fresh bool) (location, error) {
	loc := e.AtPlace
	if !filepath.IsAbs(loc.Dir) {
		return location{}, errors.New("no saved directory")
	}
	if info, err := os.Stat(loc.Dir); err != nil || !info.IsDir() {
		return location{}, errors.New("directory unavailable, check host and worktree")
	}
	var cmd []string
	var err error
	if !fresh {
		cmd, err = resumeCommand(e)
		if err != nil {
			return location{}, err
		}
		cmd = append([]string{"--"}, cmd...)
	}
	var list struct{ Sessions []location }
	if err = rex(&list, "ls", "--json"); err != nil {
		return location{}, err
	}
	var id string
	if slices.ContainsFunc(list.Sessions, func(l location) bool { return l.Session == loc.Session }) {
		var view struct {
			Windows []struct {
				location
				Layers []struct {
					Kind   string
					Blocks []location
				}
			}
		}
		if err = rex(&view, "session", "inspect", loc.Session, "--json"); err != nil {
			return location{}, err
		}
		anchor := ""
		for _, w := range view.Windows {
			if w.Tab != loc.Tab {
				continue
			}
			for _, layer := range w.Layers {
				if layer.Kind == "tiled" && len(layer.Blocks) > 0 {
					anchor = layer.Blocks[0].Block
					break
				}
			}
		}
		if anchor != "" {
			var reply struct {
				Blocks []string `json:"block_ids"`
			}
			args := []string{"split", "-s", loc.Session, "-w", loc.Tab, "-b", anchor, "-c", loc.Dir, "--json"}
			if err = rex(&reply, append(args, cmd...)...); err != nil {
				return location{}, err
			}
			if len(reply.Blocks) > 0 {
				id = reply.Blocks[0]
			}
		} else {
			var reply struct {
				Blocks []string `json:"block_ids"`
			}
			args := []string{"window", "new", "-s", loc.Session, "-c", loc.Dir, "--json"}
			if err = rex(&reply, append(args, cmd...)...); err != nil {
				return location{}, err
			}
			if len(reply.Blocks) > 0 {
				id = reply.Blocks[0]
			}
		}
	} else {
		var reply struct {
			Windows []struct {
				Blocks []string `json:"block_ids"`
			} `json:"initial_windows"`
		}
		args := []string{"new", "-c", loc.Dir, "--json"}
		if err = rex(&reply, append(args, cmd...)...); err != nil {
			return location{}, err
		}
		if len(reply.Windows) > 0 && len(reply.Windows[0].Blocks) > 0 {
			id = reply.Windows[0].Blocks[0]
		}
	}
	if id == "" {
		return location{}, errors.New("Rex did not return a new block ID")
	}
	live, err := origin(id)
	if err != nil {
		return location{}, err
	}
	if fresh {
		return live, nil
	}
	err = updateBook(func(j *journal) error {
		for i, o := range j.Entries {
			if o.sameThread(e) || o.ID == e.ID {
				j.Entries[i].Current = id
			}
		}
		return nil
	})
	return live, err
}

type foregroundProcess struct {
	Name, Cwd string
}

func foreground(block string) (foregroundProcess, error) {
	var info struct{ Foreground foregroundProcess }
	err := rex(&info, "block", "call", "-s", block, "-b", block, "process", "{}")
	return info.Foreground, err
}

func checkReceiver(block string) error {
	proc, err := foreground(block)
	if err != nil {
		return err
	}
	name := strings.TrimSuffix(strings.ToLower(proc.Name), ".exe")
	switch name {
	case "codex", "claude", "pi", "omp", "agy", "opencode", "node", "bun", "antigravity":
		return nil
	}
	return errors.New("no recognized agent process in target pane")
}

func minimized(block string) bool {
	var view struct {
		Windows []struct {
			Layers []struct {
				State  string
				Blocks []location
			}
		}
	}
	if rex(&view, "session", "inspect", block, "--json") != nil {
		return false
	}
	for _, w := range view.Windows {
		for _, l := range w.Layers {
			if l.State == "minimized" && slices.ContainsFunc(l.Blocks, func(b location) bool { return b.Block == block }) {
				return true
			}
		}
	}
	return false
}
