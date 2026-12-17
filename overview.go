package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// These hints belong to the current checkout and Rex process. Never write
// them into a prompt, send them for summarization or use them for pruning.
type workspace struct {
	Project, Branch, Tree, Subject string
	CommitTime                     int64
}

func (e entry) workKey() string { return e.AtPlace.Host + "\x00" + e.AtPlace.Dir }

func checkout(ctx context.Context, dir string) workspace {
	if !filepath.IsAbs(dir) {
		return workspace{}
	}
	git := func(args ...string) string {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "-C", dir, "-c", "core.fsmonitor=false"}, args...)...)
		cmd.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool {
			return strings.HasPrefix(strings.ToUpper(v), "GIT_")
		}), "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0")
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSuffix(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	}
	paths := strings.Split(git("rev-parse", "--show-toplevel", "--absolute-git-dir", "--path-format=absolute", "--git-common-dir"), "\n")
	if len(paths) != 3 || !filepath.IsAbs(paths[0]) {
		return workspace{}
	}
	w := workspace{Project: filepath.Base(paths[0])}
	if paths[1] != paths[2] {
		w.Tree = w.Project
		if filepath.Base(paths[2]) == ".git" {
			w.Project = filepath.Base(filepath.Dir(paths[2]))
		}
	}
	w.Branch = git("symbolic-ref", "--quiet", "--short", "HEAD")
	tip := strings.SplitN(git("log", "-1", "--no-show-signature", "--no-decorate", "--format=%ct%x00%h%x00%s"), "\x00", 3)
	if len(tip) == 3 {
		if w.Branch == "" {
			w.Branch = "detached " + tip[1]
		}
		w.CommitTime, _ = strconv.ParseInt(tip[0], 10, 64)
		subject := []rune(tip[2])
		w.Subject = string(subject[:min(len(subject), 240)])
	}
	return w
}

type programRecord struct {
	ID, App, State string
	Effective      string    `json:"effective_app"`
	Updated        time.Time `json:"updated_at"`
}

func harnessName(name string) string {
	name = strings.TrimSuffix(strings.ToLower(name), ".exe")
	switch name {
	case "claude-code":
		return "claude"
	case "antigravity":
		return "agy"
	}
	if _, ok := agentNames[name]; ok {
		return name
	}
	return ""
}

func (r programRecord) activity(e entry) string {
	name := r.Effective
	if name == "" {
		name = r.App
	}
	name = harnessName(name)
	// A nested tool in the same pane can have its own status. An earlier
	// turn's state isn't evidence about a new request.
	if r.ID != "" || name != e.Harness || r.Updated.Before(e.At.Add(-3*time.Second)) {
		return ""
	}
	switch r.State {
	case "blocked":
		return "needs input"
	case "working":
		return "working"
	case "error":
		return "error"
	case "done", "idle":
		return "idle"
	}
	return ""
}

func paneActivity(ctx context.Context, e entry) string {
	var out struct{ Records []programRecord }
	block := e.pane()
	if rexContext(ctx, "", nil, &out, "block", "call", "-s", block, "-b", block, "program_status", "{}") == nil {
		for _, r := range out.Records {
			if status := r.activity(e); status != "" {
				return status
			}
		}
	}
	return ""
}

// Probe once per recent folder and active pane on the host that owns it.
// A slow filesystem, Git or a missing Rex capability only costs a hint.
func (s *snapshot) describe(current map[string]actor) {
	s.Work = map[string]workspace{}
	s.Activity = map[string]string{}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	var jobs []func()
	var mu sync.Mutex
	dirs, panes := map[string]bool{}, map[string]bool{}
	for i := len(s.Entries) - 1; i >= 0; i-- {
		e := s.Entries[i]
		if e.AtPlace.Host != cfg.Local.ID {
			continue
		}
		key := e.workKey()
		if len(dirs) < 24 && !dirs[key] && !s.Missing[e.ID] && e.AtPlace.Dir != "" {
			dirs[key] = true
			jobs = append(jobs, func() {
				if w := checkout(ctx, e.AtPlace.Dir); w.Project != "" {
					mu.Lock()
					s.Work[key] = w
					mu.Unlock()
				}
			})
		}
		if _, ok := s.live(e); !ok || e.Harness == "" || e.Thread == "" {
			continue
		}
		if a := current[e.pane()]; a.Key == "" || a != e.actor() {
			if a.Key != "" {
				s.Activity[e.ID] = "pane reused"
			}
			continue
		}
		if len(panes) >= 24 || panes[e.pane()] {
			continue
		}
		panes[e.pane()] = true
		jobs = append(jobs, func() {
			if status := paneActivity(ctx, e); status != "" {
				mu.Lock()
				s.Activity[e.ID] = status
				mu.Unlock()
			}
		})
	}
	queue := make(chan func(), len(jobs))
	for _, job := range jobs {
		queue <- job
	}
	close(queue)
	var wg sync.WaitGroup
	for range min(4, len(jobs)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range queue {
				if ctx.Err() != nil {
					return
				}
				job()
			}
		}()
	}
	wg.Wait()
}
