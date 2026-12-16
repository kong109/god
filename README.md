# /god

A standalone Rex dashboard for prompts, handoffs and notes. Type `/god` in your shell or press **⇧⌘J** in Rex. The shortcut opens one floating dashboard in the current tab. Press it again to minimize, then again to restore your draft and use the invoking pane as the pane filter.

The first column starts with your prompts and independent notes in the tab, newest first. Each selected row opens a column for its handoffs and annotations. The right side shows the full prompt or editable note.

```text
 /god     local   Mine   Prompt
 TAB  2                │ CHILDREN  2           │ ACTIVE · codex
                       │                       │
▌○   12/16 09:14:22 ⬡  │ ○ ⬡ 12/16 09:15:03 π  │ Check why the first run is slow.
 ✓   12/15 17:50:46 ✎  │ ✓   12/16 09:14:51 ✎  │
```

The left icon identifies the sender. Blank means you and **?** means unknown. The right icon identifies the receiver. **⬡** Codex, **✳** Claude Code, **⋂** Antigravity, **π** Pi, **⌥** OMP, **▣** OpenCode and **✎** note.

## Controls

| Key | Action |
| --- | --- |
| **j / k** or **↓ / ↑** | Select older or newer |
| **h / l** or **← / →** | Move to the parent or into the child column |
| **t / p / g** | Current tab, invoking pane or Global across enrolled hosts |
| **a** | Toggle personal entries and all inputs. A delegated pane with no personal entries shows incoming work |
| **b** | Switch between children of the selected prompt and children of its whole conversation |
| **n / m / e** | New independent note, attach a note to this row, or edit a note |
| **Ctrl+S / Esc** | Save or go back. A changed draft offers save, discard or resume |
| **c** | Complete or reopen just this entry |
| **s** | Correct a prompt's sender with **m** for me, **u** for unknown or **p** to select a parent prompt and press **Enter** |
| **Enter** | Jump to the pane. From Global, offer recovery if it closed |
| **i** | Show IDs, host, directory and full timestamp |
| **d** | Review the selected entry and its descendants for deletion. **y** confirms, **Esc** keeps them |
| **x / D** | Review missing directories, then review all eligible branches for pruning |
| **v** | Browse old directory notes. **n** copies one to this tab, **m** attaches a copy to the prior selection |
| **Page Up / Page Down** | Scroll text |
| **r / ? / q** | Refresh, help or quit |

Moved panes stay gray in their original tab. Use Global to follow them. When a pane closes, **Enter** in Global offers **y** to request the saved conversation by ID, or **f** to open a fresh shell in the saved directory. Recovery reuses surviving Rex containers and creates only what the selected conversation needs. The harness must still have that conversation. Recovery passes its ID to the harness and never replays the original prompt. A standalone note has no agent conversation.

If the saved directory is missing, you can keep the history or review deletion. Bulk pruning skips branches with a live pane or an unverified directory. The dashboard checks again before deleting. Deletion requires connectivity to enrolled hosts and affects dashboard records only. Cross-host writes are independent. If one fails, refresh and review the remaining records.

## Install

Use Go 1.22 or later. Inside a Rex terminal on each participating account, run the following from a checkout.

```sh
mkdir -p "$HOME/.local/bin"
go build -o "$HOME/.local/bin/god-notes" .
"$HOME/.local/bin/god-notes" install
```

On Windows, build to `$HOME/.local/bin/god-notes.exe` and run the executable with `install`. Put that directory on your PATH for command-line use. Add the appropriate shortcut to your shell startup file.

```sh
# zsh
alias /god='"$HOME/.local/bin/god-notes"'

# Bash
function /god() { "$HOME/.local/bin/god-notes" "$@"; }
```

```powershell
Set-Alias /god "$HOME/.local/bin/god-notes.exe"
```

Installation adds two Rex actions, the keyboard shortcut, the `god-send` skill and six adapters. It merges hooks with existing settings. Check the new **UserPromptSubmit** command in Codex's `/hooks` review before trusting it. Start fresh harness sessions to load the adapters. Run `god-notes install` again after updating the binary or changing harness versions.

| Harness | Adapter |
| --- | --- |
| Codex | `$CODEX_HOME/hooks.json` or `~/.codex/hooks.json` |
| Claude Code | `~/.claude/settings.json` |
| Antigravity | `~/.gemini/config/hooks.json` |
| Pi / OMP | `~/.pi/agent/extensions/god-notes.js` and `~/.omp/agent/extensions/god-notes.js` |
| OpenCode | `~/.config/opencode/plugins/god-notes.js` |

Capture requires a Rex block in the hook environment. For OpenCode v2, launch with `opencode --standalone` for a server tied to the invoking pane. A shared or detached server may lack the right pane identity. Only new submissions exposed by harness hooks are captured. A native subagent that emits no input event cannot be traced through that hook.

## Tracked handoffs

Use `god-notes here` in the sending pane to list prompt IDs, newest first. Check that the target pane is ready for input, then submit once through Rex.

```sh
god-notes send PARENT_ID HOST BLOCK_ID < prompt.txt
god-notes complete ENTRY_ID [HOST]
god-notes reopen ENTRY_ID [HOST]
```

The receiver matches the target block and prompt digest for two minutes. A tracking ID confirms submission to Rex. The receiving hook creates the child entry. Direct terminal pastes and ordinary Rex sends can look identical to typing. Use a tracked send to preserve the parent, or correct the sender with **s**. Conversation hints from harnesses can also link a child to the most recent matching parent prompt.

## Hosts and storage

Each host keeps its own plain-text JSON history under `$XDG_DATA_HOME/god`, defaulting to `~/.local/share/god`. Prompts can contain private information. Use `god-notes pause` and `god-notes unpause` to control local capture. Entries stay until you remove them. Back up the directory to preserve history.

The installer records the local Rex host ID in `hosts.json`. Give each host a distinct `Local.Name` and add the other hosts to its `Peers` list. Preserve the generated program paths. Use the other machine's `Local.ID` and a route accepted by `rex -S` from this machine.

```json
{
  "Local": { "Name": "laptop", "ID": "local-rex-host-id" },
  "Peers": [
    { "Name": "build", "ID": "remote-rex-host-id", "Route": "build" }
  ]
}
```

For a single relay hop, add `"Via": "laptop"` to a peer reachable through the enrolled laptop. Run `god-notes doctor` on each machine to check routes. Jumps require the same labeled Rex client to be connected at the destination.

The dashboard reads remote history into memory over Rex to show linked branches and Global. It keeps no permanent copy of remote prompts. The `god_history` action uses existing Rex account access, including for edits and deletion. Only enroll accounts you trust. No additional network service is required.

Outside Rex, or with `/god directory`, the original directory notebook remains available. It keeps separate files keyed by resolved directory. **n** adds a note, **Enter** edits, **Ctrl+S** saves and **d** requests deletion.

## Development

Run `go test -race ./...` and `go vet ./...`. See the [dashboard decisions](docs/dashboard.md), [glossary](GLOSSARY.md) and [storage design](docs/decisions/0001-history.md).

[MIT license](LICENSE)
