# /god

A terminal notebook for the directory you're working in. Run `/god` in a shell or press **⇧⌘J** in Rex to open a floating pane. Each directory gets its own notes, including separate Git worktrees.

```text
  /god    ~/projects/example
                        │
  NOTES  3              │ PREVIEW
                        │
▌ 2026-12-13  16:03:22  │ Reproduce the timeout on a cold start.
  2026-12-13  13:41:15  │ Check the connection pool first.
  2026-12-12  09:12:50  │
                        │
 n new    j/k move    ↵ edit    d delete    r reload    q quit
```

Press **n**, type a note, then press **Ctrl+S**. The list shows creation times in your local time zone, newest first. Editing a note keeps its place in the list.

| Key | Action |
| --- | --- |
| **n** or **a** | Start a note |
| **j** / **k** or **↓** / **↑** | Select an older or newer note |
| **Page Down** / **Page Up** or **Ctrl+F** / **Ctrl+B** | Scroll a long note |
| **Enter** or **e** | Edit the selected note |
| **Ctrl+S** | Save and return to the list |
| **Esc** in the editor | Go back. With unsaved changes, press **s** to save, **d** to discard or **Esc** to resume editing |
| **d**, then **y** | Delete the selected note |
| **r** | Reload from disk |
| **q** or **Esc** in the list | Quit |

## Install

Use Go 1.22 or later on macOS or Linux. From a checkout of this repository, run

```sh
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/god-notes" .
```

Add this alias to `~/.zshrc` and open a new shell. It leaves the GNU Coreutils command `god` available.

```sh
alias /god='"$HOME/.local/bin/god-notes"'
```

For scripts, invoke `"$HOME/.local/bin/god-notes"` directly.

## Rex on macOS

Copy `rex/god-notes.lua` to `~/.config/rex/`. Add these lines to `~/.config/rex/init.lua`.

```lua
require("god-notes")
rex.bind("shift+cmd+j", "god_notes")
```

Run `rex config check && rex config reload`. Press **⇧⌘J** or select **Toggle Directory Notes** in the command palette. The first press opens notes in the invoking terminal's directory. Press again to minimize the pane, then again to restore it with focus. Each tab has its own pane. Your draft and cursor stay where you left them.

To switch directories in the same tab, quit with **q** from the notes list, then open notes from the new directory.

## Storage

Notes live in `$XDG_DATA_HOME/god`, defaulting to `~/.local/share/god`. Each directory has a plain-text JSON file named with the SHA-256 hash of its absolute path after resolving symlinks. Back up this folder to preserve your notes. Moving or renaming a directory changes which notebook opens.

Each save takes a file lock, reads the latest notes, and replaces the JSON file atomically. If another pane changed the same note, copy your draft before discarding it and pressing **r** to reload.

## Development

Run `go test ./...` and `go vet ./...`. Rebuild with the install command to update both the shell command and the Rex action.

[MIT license](LICENSE)
