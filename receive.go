package main

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Upload to a fresh name in the remote home. Only this generated basename
// enters shell source. Host labels, paths and IDs are separate arguments.
func (r remoteSession) deploy(binary, target, id, back string) (err error) {
	data, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	stage := ".god-install-" + uid()
	win := strings.HasPrefix(target, "windows/")
	if win {
		stage += ".exe"
	}
	var home string
	if win {
		home, err = r.run("cmd.exe", "/d", "/c", "echo %USERPROFILE%")
	} else {
		home, err = r.run("sh", "-c", `printf '%s' "$HOME"`)
	}
	if err != nil || home == "" {
		return errors.New("cannot determine remote home")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err = rexContext(ctx, r.route, nil, nil, "--timeout", "90s", "cp", "-s", r.session, binary, ":"+stage); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	defer func() {
		var clean error
		if win {
			_, clean = r.run("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `Remove-Item -LiteralPath (Join-Path $HOME '`+stage+`') -ErrorAction Stop`)
		} else {
			_, clean = r.run("sh", "-c", `rm "$HOME/$1"`, "god", stage)
		}
		if clean != nil {
			err = errors.Join(err, fmt.Errorf("clean up %s: %w", stage, clean))
		}
	}()
	var hash, path string
	if win {
		path = home + `\` + stage
		hash, err = r.run("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `(Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $HOME '`+stage+`')).Hash`)
	} else {
		path = home + "/" + stage
		hash, err = r.run("sh", "-c", `set -e
file="$HOME/$1"
chmod 700 "$file"
if command -v sha256sum >/dev/null; then sha256sum < "$file"; else shasum -a 256 < "$file"; fi`, "god", stage)
	}
	if err != nil {
		return fmt.Errorf("check uploaded file: %w", err)
	}
	words := strings.Fields(hash)
	if len(words) == 0 || !strings.EqualFold(words[0], hex.EncodeToString(sum[:])) {
		return errors.New("uploaded binary checksum mismatch")
	}
	argv := []string{path, "__receive-install", id, r.route}
	if back != "" {
		argv = append(argv, back, cfg.Local.ID)
	}
	output, err := r.run(argv...)
	if err != nil {
		return fmt.Errorf("remote setup: %w", err)
	}
	if !strings.Contains(output, "Installed standalone adapters on") {
		return errors.New("remote setup did not confirm installation")
	}
	return nil
}

// Run inside the remote Rex account. Everything except the executable and
// the requested route is discovered on that host by the normal installer.
func receiveInstall(args []string) error {
	if len(args) != 2 && len(args) != 4 {
		return errors.New("invalid remote setup arguments")
	}
	id, err := identity("")
	if err != nil {
		return err
	}
	if id != args[0] || cfg.Local.ID != "" && cfg.Local.ID != id {
		return errors.New("wrong destination Rex host")
	}
	cfg.Local.ID = id
	if cfg.Local.Name == "" || cfg.Local.Name == "local" {
		cfg.Local.Name = args[1]
	}
	if len(args) == 4 {
		sender, err := identity(args[2])
		if err != nil {
			return err
		}
		if sender != args[3] {
			return errors.New("wrong return route")
		}
		cfg, err = cfg.withPeer(args[2], sender)
		if err != nil {
			return err
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	bin := filepath.Join(home, ".local", "bin", "god-notes")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	src, err := os.Executable()
	if err != nil {
		return err
	}
	return replaceProgram(src, bin, install)
}

func replaceProgram(src, bin string, setup func() error) error {
	if src == bin {
		return errors.New("expected a staged installer")
	}
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		return err
	}
	prior, err := os.Lstat(bin)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if prior != nil {
		if !prior.Mode().IsRegular() {
			return fmt.Errorf("cannot replace non-regular file %s", bin)
		}
		info, err := buildinfo.ReadFile(bin)
		if err != nil || info.Path != "github.com/kong109/god" {
			return fmt.Errorf("unrecognized program at %s", bin)
		}
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	temp := bin + ".new-" + uid()
	if err = os.WriteFile(temp, data, 0755); err != nil {
		return err
	}
	defer os.Remove(temp)
	backup := bin + ".previous-" + uid()
	if prior != nil {
		if runtime.GOOS == "windows" {
			err = os.Rename(bin, backup)
		} else {
			err = os.Link(bin, backup)
		}
		if err != nil {
			return err
		}
	}
	if err = os.Rename(temp, bin); err == nil {
		if err = setup(); err == nil {
			if prior != nil {
				return os.Remove(backup)
			}
			return nil
		}
		if prior == nil || runtime.GOOS == "windows" {
			err = errors.Join(err, os.Remove(bin))
		}
	} else if prior != nil && runtime.GOOS != "windows" {
		return errors.Join(err, os.Remove(backup))
	}
	if prior != nil {
		err = errors.Join(err, os.Rename(backup, bin))
	}
	return err
}
