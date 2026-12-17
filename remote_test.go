package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestEnrollOnlyVerifiedRoute(t *testing.T) {
	s := settings{Local: peer{ID: "me", Name: "desk"}, Peers: []peer{{ID: "a", Name: "work", Route: "build"}, {ID: "b", Name: "relay", Via: "work"}}}
	for _, bad := range [][2]string{{"work", "other"}, {"build", "other"}, {"relay", "b"}, {"other", "me"}, {"desk", "c"}, {"other", "a"}} {
		if _, err := s.withPeer(bad[0], bad[1]); err == nil {
			t.Errorf("allowed conflict %v", bad)
		}
	}
	result, err := s.withPeer("build", "a")
	if err != nil || !reflect.DeepEqual(result, s) {
		t.Fatal("did not preserve the existing peer name", err)
	}
	result, err = s.withPeer("new", "c")
	if err != nil || len(result.Peers) != 3 || len(s.Peers) != 2 {
		t.Fatal(err)
	}
	if result.Peers[2] != (peer{ID: "c", Name: "new", Route: "new"}) {
		t.Fatal("wrong new peer")
	}
}

func TestRemotePreviewEmptyServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	root := t.TempDir()
	fake := filepath.Join(root, "rex")
	script := `#!/bin/sh
echo "$*" >> "$FAKE_LOG"
case "$1" in
  hosts) echo '{"hosts":[{"host":{"label":"build"}},{"label":"second"}]}'; exit;;
  whoami) echo '{"host_id":"home"}'; exit;;
esac
case "$4" in
  whoami) echo '{"host_id":"remote"}';;
  ls) echo '{"sessions":[]}';;
  new) echo '{"session_id":"session:temp"}';;
  kill) test "$5" = session:temp;;
  --timeout)
    data=$(cat)
    case "$data" in
      *uname*) echo '{"ok":true,"output":"Linux x86_64"}';;
      *return-home*) echo '{"ok":true,"output":"{\"host_id\":\"home\"}"}';;
      *whoami*) echo '{"ok":true,"output":"{\"host_id\":\"remote\"}"}';;
      *) exit 4;;
    esac;;
  *) exit 3;;
esac
`
	if err := os.WriteFile(fake, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(root, "calls")
	t.Setenv("FAKE_LOG", log)
	t.Setenv("XDG_DATA_HOME", root)
	before := cfg
	t.Cleanup(func() { cfg = before })
	cfg = settings{Rex: fake, Local: peer{ID: "home", Name: "here"}}
	for _, args := range [][]string{{"build", "unknown"}, {"build", "build"}, {"--all", "build"}} {
		if installRemote(args) == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	data, _ := os.ReadFile(log)
	if strings.Contains(string(data), "-S ") {
		t.Fatal("contacted hosts before validating full list")
	}
	if err := installRemote([]string{"--dry-run", "--back", "return-home", "--source", ".", "--all"}); err != nil {
		t.Fatal(err)
	}
	if err := installRemote([]string{"--back", "wrong", "build"}); err == nil {
		t.Fatal("accepted wrong return route")
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	calls := string(data)
	if strings.Contains(calls, " cp ") || strings.Count(calls, "kill session:temp") != 3 || len(cfg.Peers) > 0 {
		t.Fatalf("preview side effects or leaked session: %s", calls)
	}
	if _, err := os.Stat(filepath.Join(rootDir(), "hosts.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview wrote settings")
	}
}

func TestReplaceProgramRefusesUnrelatedFiles(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, "stage")
	dest := filepath.Join(dir, "god-notes")
	if err := os.WriteFile(stage, []byte("sample"), 0700); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("failed to configure")
	if err := replaceProgram(stage, dest, func() error { return fail }); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("left incomplete install")
	}
	if err := os.WriteFile(dest, []byte("other tool"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replaceProgram(stage, dest, func() error { return nil }); err == nil {
		t.Fatal("replaced another program")
	}
	if contents, err := os.ReadFile(dest); err != nil || string(contents) != "other tool" {
		t.Fatal("changed existing file")
	}
}
