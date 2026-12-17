package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed assets/* rex/*.lua
var files embed.FS

func asset(name string) string {
	b, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(b)
}
func put(path, text string) error {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if string(old) == text {
		return nil
	}
	return writeText(path, text)
}

func writeText(path, text string) error {
	var err error
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".install-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(text)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
func hookConfig(path, h, bin string) error {
	config := map[string]any{}
	data, err := os.ReadFile(path)
	if err == nil {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		if err = dec.Decode(&config); err != nil || config == nil {
			return fmt.Errorf("invalid hook file %s", path)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	key, event := "hooks", "UserPromptSubmit"
	if h == "agy" {
		key, event = "god-notes", "PreInvocation"
	}
	if config[key] == nil {
		config[key] = map[string]any{}
	}
	group, ok := config[key].(map[string]any)
	if !ok {
		return fmt.Errorf("unexpected %s in %s", key, path)
	}
	if group[event] == nil {
		group[event] = []any{}
	}
	arr, ok := group[event].([]any)
	if !ok {
		return fmt.Errorf("unexpected %s", event)
	}
	command := `"` + bin + `" hook ` + h
	if runtime.GOOS == "windows" {
		command = strings.ReplaceAll(command, `\`, "/")
	}
	for _, item := range arr {
		m, _ := item.(map[string]any)
		records, _ := m["hooks"].([]any)
		for _, v := range append(records, item) {
			if rec, _ := v.(map[string]any); rec["command"] == command {
				return nil
			}
		}
	}
	hook := map[string]any{"type": "command", "command": command, "timeout": 5}
	if h != "agy" {
		hook = map[string]any{"hooks": []any{hook}}
	}
	group[event] = append(arr, hook)
	out, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	return put(path, string(out)+"\n")
}
func install() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	join := filepath.Join
	win := runtime.GOOS == "windows"
	bin := join(home, ".local", "bin", "god-notes")
	if win {
		bin += ".exe"
	}
	if _, err = os.Stat(bin); err != nil {
		return fmt.Errorf("install the executable at %s first", bin)
	}
	rexdir := join(home, ".config", "rex")
	if win {
		rexdir = join(os.Getenv("APPDATA"), "rex")
	}
	if cfg.Programs == nil {
		cfg.Programs = map[string]string{}
	}
	for _, h := range []string{"codex", "agy", "claude", "pi", "omp", "opencode"} {
		if path, err := exec.LookPath(h); err == nil {
			cfg.Programs[h] = path
		} else {
			fmt.Println(h, "missing from PATH")
		}
	}
	cfg.Rex, err = exec.LookPath("rex")
	if err != nil {
		return err
	}
	var info struct {
		ID string `json:"host_id"`
	}
	if err = rex(&info, "whoami", "--json"); err != nil {
		return err
	}
	if cfg.Local.ID != "" && cfg.Local.ID != info.ID {
		return errors.New("host identity mismatch")
	}
	cfg.Local.ID = info.ID
	if cfg.Local.Name == "" {
		cfg.Local.Name = "local"
	}
	for _, name := range []string{"god-notes.lua", "god-history.lua"} {
		if err = put(join(rexdir, name), asset("rex/"+name)); err != nil {
			return err
		}
	}
	init := join(rexdir, "init.lua")
	raw, err := os.ReadFile(init)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	text := string(raw)
	if !strings.Contains(text, `require("god-notes")`) {
		text = "require(\"god-notes\")\nrex.bind(\"shift+cmd+j\", \"god_notes\")\n" + text
	}
	if !strings.Contains(text, `require("god-history")`) {
		text = "require(\"god-history\")\n" + text
	}
	if err = put(init, text); err != nil {
		return err
	}
	if err = rex(nil, "config", "check"); err != nil {
		_ = put(init, string(raw))
		return err
	}
	if err = rex(nil, "config", "reload"); err != nil {
		return err
	}
	codex := os.Getenv("CODEX_HOME")
	if codex == "" {
		codex = join(home, ".codex")
	}
	for h, p := range map[string]string{"codex": join(codex, "hooks.json"), "claude": join(home, ".claude", "settings.json"), "agy": join(home, ".gemini", "config", "hooks.json")} {
		if err = hookConfig(p, h, bin); err != nil {
			return err
		}
	}
	for h, dir := range map[string]string{"opencode": ".config/opencode/plugins", "pi": ".pi/agent/extensions", "omp": ".omp/agent/extensions"} {
		script := "pi"
		if h == "opencode" {
			script = "opencode"
			if ver, err := exec.Command("opencode", "--version").Output(); err == nil && strings.HasPrefix(strings.TrimPrefix(strings.TrimSpace(string(ver)), "opencode v"), "1.") {
				script = "opencode1"
			}
		}
		quoted, _ := json.Marshal(bin)
		src := strings.NewReplacer("__GOD_BINARY__", string(quoted), "__GOD_HARNESS__", fmt.Sprintf("%q", h)).Replace(asset("assets/adapter.js")) + asset("assets/"+script+".js")
		if err = put(join(home, dir, "god-notes.js"), src); err != nil {
			return err
		}
	}
	if err = put(join(home, ".config", "opencode", "commands", "god.md"), asset("assets/opencode-command.md")); err != nil {
		return err
	}
	// Pi discovers shared skills itself. Retire only exact installer copies,
	// leaving locally customized skills intact.
	for name, src := range map[string]string{"god": "assets/god/SKILL.md", "god-send": "assets/SKILL.md"} {
		path := join(home, ".pi", "agent", "skills", name, "SKILL.md")
		if data, err := os.ReadFile(path); err == nil && string(data) == asset(src) {
			if err = os.Remove(path); err != nil {
				return err
			}
			_ = os.Remove(filepath.Dir(path))
		}
	}
	for _, d := range []string{".agents/skills", ".claude/skills", ".omp/agent/skills", ".gemini/skills", ".config/opencode/skills"} {
		skill := asset("assets/god/SKILL.md")
		switch d {
		case ".claude/skills":
			skill += "\nFor this Claude invocation append `--agent claude ${CLAUDE_SESSION_ID}` to the command. The user's arguments are `$ARGUMENTS`.\n"
		case ".gemini/skills":
			skill += "\nAppend `--harness agy` to the command.\n"
		case ".config/opencode/skills":
			skill += "\nAppend `--harness opencode` to the command.\n"
		}
		if err = put(join(home, d, "god", "SKILL.md"), skill); err != nil {
			return err
		}
		if err = put(join(home, d, "god-send", "SKILL.md"), asset("assets/SKILL.md")); err != nil {
			return err
		}
	}
	if err = saveJSON(join(rootDir(), "hosts.json"), cfg); err != nil {
		return err
	}
	cacheArtwork()
	fmt.Println("Installed standalone adapters on", cfg.Local.Name)
	return nil
}
