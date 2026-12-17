package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const remoteUsage = "god-notes install-remote [--dry-run] [--source DIR] [--back LABEL] HOST... | --all"

// The Rex host catalog's IDs identify saved routes. Only whoami identifies
// the server behind a route. A label alone must never replace an enrollment.
type rexIdentity struct {
	ID string `json:"host_id"`
}

func identity(route string) (string, error) {
	var info rexIdentity
	if err := rexCall(route, nil, &info, "whoami", "--json"); err != nil {
		return "", err
	}
	if info.ID == "" {
		return "", errors.New("Rex did not return a host ID")
	}
	return info.ID, nil
}

func hostLabels() ([]string, error) {
	var list struct {
		Hosts []struct {
			Label string
			Host  struct{ Label string }
		}
	}
	if err := rex(&list, "hosts", "--json"); err != nil {
		return nil, err
	}
	var labels []string
	for _, record := range list.Hosts {
		label := record.Host.Label
		if label == "" {
			label = record.Label
		}
		if label != "" && !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}
	slices.Sort(labels)
	return labels, nil
}

func (s settings) withPeer(label, id string) (settings, error) {
	if id == "" || id == s.Local.ID || label == "" || label == s.Local.Name || label == s.Local.ID {
		return s, fmt.Errorf("cannot enroll %q as a separate host", label)
	}
	known := false
	for _, p := range s.Peers {
		if p.ID == id {
			if p.Route != label || p.Via != "" {
				return s, fmt.Errorf("already enrolled as %q on another route", p.Name)
			}
			known = true
		} else if p.Name == label || p.Route == label || p.ID == label || p.Name == id {
			return s, fmt.Errorf("route %q conflicts with an existing enrollment", label)
		}
	}
	if !known {
		s.Peers = append(slices.Clone(s.Peers), peer{ID: id, Name: label, Route: label})
	}
	return s, nil
}

func installRemote(args []string) error {
	fs := flag.NewFlagSet("install-remote", flag.ContinueOnError)
	all := fs.Bool("all", false, "install on every listed Rex host")
	dry := fs.Bool("dry-run", false, "check targets without building, copying or installing")
	back := fs.String("back", "", "verified Rex route back to this machine from each target")
	src := fs.String("source", "", "God checkout to build for other operating systems and CPUs")
	fs.Usage = func() { fmt.Fprintln(fs.Output(), remoteUsage); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if cfg.Local.ID == "" {
		return errors.New("run god-notes install in a local Rex pane first")
	}
	labels, err := hostLabels()
	if err != nil {
		return err
	}
	targets := fs.Args()
	if *all {
		if len(targets) > 0 {
			return errors.New("use either named hosts or --all")
		}
		targets = labels
	}
	if len(targets) == 0 {
		if len(labels) == 0 {
			fmt.Println("No Rex hosts configured")
		} else {
			fmt.Println("Rex hosts:", strings.Join(labels, ", "))
		}
		fmt.Println(remoteUsage)
		return nil
	}
	local, err := identity("")
	if err != nil {
		return err
	}
	if local != cfg.Local.ID {
		return errors.New("local Rex host identity mismatch")
	}
	for i, name := range targets {
		if !slices.Contains(labels, name) {
			return fmt.Errorf("unknown Rex host %q", name)
		}
		if slices.Contains(targets[:i], name) {
			return fmt.Errorf("duplicate Rex host %q", name)
		}
	}
	var builds remoteBuilds
	builds.source = *src
	defer builds.close()
	var failures []error
	for _, host := range targets {
		if err := setupHost(host, *back, *dry, &builds); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", host, err))
		}
	}
	return errors.Join(failures...)
}

type remoteSession struct{ route, session string }

// rex.exec runs on the invoking machine. rex.exec.session launches a
// separate command in the chosen session's host environment, with no keys
// sent to any existing terminal.
const sessionExec = `local p,err=rex.exec.session(rex.args.argv,{timeout=60})
if not p then return {ok=false,output=tostring(err)} end
return {ok=p.ok,output=p.output or p.stdout or ""}`

func (r remoteSession) run(argv ...string) (string, error) {
	input, err := json.Marshal(map[string][]string{"argv": argv})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	var out struct {
		OK     bool
		Output string
	}
	err = rexContext(ctx, r.route, input, &out, "--timeout", "70s", "do", "-s", r.session, "-e", sessionExec, "--args", "-", "--json")
	if err != nil {
		return "", err
	}
	if !out.OK {
		return "", fmt.Errorf("%s failed (%s)", argv[0], clip(out.Output, 320))
	}
	return strings.TrimSpace(out.Output), nil
}

func (r remoteSession) platform() (string, error) {
	info, err := r.run("uname", "-sm")
	if err != nil || strings.HasPrefix(info, "MINGW") || strings.HasPrefix(info, "MSYS") {
		arch, err := r.run("cmd.exe", "/d", "/c", "echo %PROCESSOR_ARCHITECTURE%")
		if err != nil {
			return "", fmt.Errorf("cannot detect remote platform: %w", err)
		}
		info = "Windows " + arch
	}
	switch strings.ToLower(info) {
	case "darwin arm64":
		return "darwin/arm64", nil
	case "darwin x86_64":
		return "darwin/amd64", nil
	case "linux x86_64":
		return "linux/amd64", nil
	case "linux aarch64", "linux arm64":
		return "linux/arm64", nil
	case "windows amd64":
		return "windows/amd64", nil
	case "windows arm64":
		return "windows/arm64", nil
	}
	return "", fmt.Errorf("unsupported target %q", clip(info, 80))
}

func (r remoteSession) checkRoute(route, want string) error {
	args := []string{"rex"}
	if route != "" {
		args = append(args, "-S", route, "--autostart=false")
	}
	out, err := r.run(append(args, "whoami", "--json")...)
	if err != nil {
		return err
	}
	var info rexIdentity
	if json.Unmarshal([]byte(out), &info) != nil || info.ID != want {
		return errors.New("remote Rex host identity mismatch")
	}
	return nil
}

func setupHost(label, back string, dry bool, b *remoteBuilds) (err error) {
	id, err := identity(label)
	if err != nil {
		return err
	}
	next, err := cfg.withPeer(label, id)
	if err != nil {
		return err
	}
	var listing struct {
		Sessions []struct {
			ID string `json:"session_id"`
		}
	}
	if err = rexCall(label, nil, &listing, "ls", "--json"); err != nil {
		return err
	}
	r := remoteSession{route: label}
	if len(listing.Sessions) > 0 {
		r.session = listing.Sessions[0].ID
	} else {
		var temp struct {
			ID string `json:"session_id"`
		}
		if err = rexCall(label, nil, &temp, "new", "god-install-"+uid(), "--json"); err != nil {
			return err
		}
		if !strings.HasPrefix(temp.ID, "session:") {
			return errors.New("temporary Rex session unavailable")
		}
		r.session = temp.ID
		defer func() {
			if e := rexCall(label, nil, nil, "kill", temp.ID); e != nil {
				err = errors.Join(err, fmt.Errorf("close installer session %s: %w", temp.ID, e))
			}
		}()
	}
	if r.session == "" {
		return errors.New("Rex session ID missing")
	}
	if err = r.checkRoute("", id); err != nil {
		return err
	}
	if back != "" {
		if err = r.checkRoute(back, cfg.Local.ID); err != nil {
			return fmt.Errorf("return route %q: %w", back, err)
		}
	}
	target, err := r.platform()
	if err != nil {
		return err
	}
	path, err := b.binary(target, dry)
	if err != nil {
		return err
	}
	fmt.Printf("%s  %s  %s\n", label, target, path)
	if dry {
		return nil
	}
	if err = r.deploy(path, target, id, back); err != nil {
		return err
	}
	// Verify the actual dashboard API before recording the peer.
	before := cfg
	cfg = next
	if _, err = call(id, request{Op: "ping"}); err != nil {
		cfg = before
		return fmt.Errorf("installed but dashboard did not answer: %w", err)
	}
	if err = saveJSON(filepath.Join(rootDir(), "hosts.json"), cfg); err != nil {
		cfg = before
		return fmt.Errorf("installed but local enrollment failed: %w", err)
	}
	fmt.Println(label, "installed and verified")
	return nil
}

type remoteBuilds struct{ source, dir string }

func (b *remoteBuilds) close() {
	if b.dir != "" {
		_ = os.RemoveAll(b.dir)
	}
}
func godSource(dir string) bool {
	if dir == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	return err == nil && strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0]) == "module github.com/kong109/god"
}
func (b *remoteBuilds) binary(target string, dry bool) (string, error) {
	if target == runtime.GOOS+"/"+runtime.GOARCH && b.source == "" {
		return os.Executable()
	}
	source := b.source
	if source == "" {
		source = cfg.Source
	}
	if b.source == "" && !godSource(source) && godSource(".") {
		source, _ = os.Getwd()
	}
	if !godSource(source) {
		return "", errors.New("use --source DIR with a God checkout to build " + target)
	}
	if _, err := exec.LookPath("go"); err != nil {
		return "", fmt.Errorf("building %s locally requires Go: %w", target, err)
	}
	if dry {
		return "build from " + source, nil
	}
	if b.dir == "" {
		dir, err := os.MkdirTemp("", "god-remote-*")
		if err != nil {
			return "", err
		}
		b.dir = dir
	}
	system, arch, _ := strings.Cut(target, "/")
	bin := filepath.Join(b.dir, "god-notes-"+system+"-"+arch)
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	cmd := exec.Command("go", "build", "-mod=readonly", "-trimpath", "-o", bin, ".")
	cmd.Dir = source
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOOS="+system, "GOARCH="+arch)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("build %s: %w", target, err)
	}
	return bin, nil
}
