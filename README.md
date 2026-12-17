# /god

A standalone Rex dashboard for prompts, handoffs and notes. Type `/god` in your shell or press **⇧⌘J** in Rex. The shortcut opens one floating dashboard in the current tab. Press it again to minimize, then again to restore your draft and use the invoking pane as the pane filter.

Press **?** in any browser view to open the same keyboard guide. **Tab** or **h / l** switches sections, **j / k** scrolls, and **Esc** returns to your selection. The standalone directory notebook has its own section.

## Resume work

The dashboard opens on your most recent conversations across all enrolled hosts. Scan the project, topic, agent and time since the last entry. The selected conversation shows your last request, earlier requests, any next step and the latest note. You can use it without writing anything.

```text
  /god    Resume    All hosts · Mine
  RECENT    1 / 2               │
                                │  ⬡  web / checkout  ·  Codex          idle
▌ ⬡  web / checkout         8m  │  laptop  ·  fix-checkout  ·  worktree
▌ → Try a declined card         │  /work/checkout
▌ Codex · here            idle  │
                                │  NEXT STEP    n edit   c done
  ✳  docs                  1h  │  Try a declined card
  Review the install guide      │
  Claude · desktop     working  │  LAST REQUEST   Wed 15:19  ·  summary
                                │  Handle payment retries after a timeout.
```

| Key | From Resume |
| --- | --- |
| **j / k** or **↓ / ↑** | Move between conversations. **Page Up / Down** moves by a screen |
| **Enter** | Focus the Rex pane or offer recovery if it closed |
| **/** | Filter as you type. Mix words from the project, folder, host, branch, agent, commit subject, original prompt, summary or note. **Enter** applies the filter. **Esc** cancels typing or clears applied filters |
| **l** or **→** | Open history at the selected prompt or note. **Esc** returns to Resume |
| **n** | Write or edit a next step for this conversation. **Enter** saves and **Esc** cancels |
| **c** | Finish the next step. The completed note stays in history |
| **f / o** | Toggle conversations with next steps or open panes only |
| **!** | Select the next conversation where Rex reports a request for input |
| **p / t / g** | Invoking pane, current tab or all hosts |
| **a** | Include agent and system inputs or return to personal entries |
| **Space** | Switch between summaries and originals across conversations |
| **N / m** | Write an independent note here or annotate the selected entry |
| **X** | Review closed history on all hosts. **a** includes all confirmed closed panes. **y** deletes the selection |
| **r / ? / q** | Refresh, help or quit |

Search results show one row per conversation. If a word only occurs in an older entry, the preview shows the newest matching entry. **Enter** then tries to jump to that entry and **l** opens its history. A search that matches the project or agent alone keeps the normal resume action.

Rex activity is a hint about the current turn. **Idle** says nothing about whether you consider the task complete. **Open** means the pane exists without a verified activity report. **Pane reused** means another conversation was last recorded there. Enter opens the current pane. Gray rows retain closed, moved or missing work for review.

The owning host checks recent folders for Git project, worktree, branch and latest commit information. A commit belongs to the checkout and could be anyone's work. Plain folders still show their directory. Each refresh checks up to 24 folders and 24 active panes per host within a short time limit. These details are temporary and stay out of the journal and summary requests.

## Conversation history

Each row identifies an agent conversation by project, time and a short identifier. A conversation follows a resumed agent to its new block. If a harness supplies no conversation ID, the dashboard groups its entries by pane.

```text
 /god    local   Mine   Conversation
 AGENTS 2 · TAB     │ Codex         │ › Claude · 2  │ PROMPTS  1/2
                    │               │               │
▌⬡  Codex · god     │ Prompts     4 │▌Prompts     2 │ ▌○ ⬡ 12/16 09:14:22 ✳
  12/16 09:14 f07ab │ Notes       1 │ Notes       0 │   Check why the first run is slow.
 ✳  Claude · web    │               │               │
  12/15 17:50 708ac │ CONTACTED 1   │ CONTACTED 1   │  ✓ ⬡ 12/16 09:10:04 ✳
                    │▌✳  Claude     │ π  Pi         │   Review the startup trace.
```

Select **Prompts** or **Notes** to see that list in the content pane. Beneath those choices, **Contacted** lists the conversations the agent sent work to. Selecting one opens its own menu, recursively. On narrow screens the root stays pinned and the middle columns follow the selection.

**Mine** shows conversations whose first recorded request came from you, plus independent notes in the current scope. A follow-up or a note on a delegated conversation stays with that conversation under **Contacted**. The opener is checked across tabs and panes, skipping system notifications. Press **a** to see all inputs, including launches with no verified parent.

A **›** beside a prompt marks a handoff or annotation. The left icon identifies the sender. Blank means you, **?** means unknown and **⚙** marks a system notification. The right icon identifies the receiver. **⬡** Codex, **✳** Claude Code, **⋂** Antigravity, **π** Pi, **⌥** OMP, **▣** OpenCode and **✎** note.

### History controls

| Key | Action |
| --- | --- |
| **j / k** or **↓ / ↑** | Move through agents, menu choices or entries in the focused column |
| **h / l** or **← / →** | Move one column left or right. **Tab** advances and wraps from the content pane to the first column |
| **t / p / g** | Current tab, invoking pane or Global across enrolled hosts |
| **a** | Toggle personal entries and all inputs. A delegated pane with no personal entries shows incoming work |
| **b** | Limit contacts to those reached from the selected prompt. Press again to restore the whole conversation |
| **n / m / e** | Write a conversation note, annotate the selected entry, or edit a note. **N** creates an independent note in the invoking pane |
| **Ctrl+S / Esc** | Save or go back. A changed draft offers save, discard or resume |
| **c** | Complete or reopen just this entry |
| **s** | Correct a prompt's sender with **m** for me, **u** for unknown or **p** to select a parent prompt and press **Enter** |
| **Enter** | Recover a closed agent, enter the next column or jump to the selected prompt or note |
| **Space** | Toggle originals and summaries across entries |
| **i** | Show IDs, host, directory and full timestamp |
| **d** | Review the selected entry and its descendants for deletion. **y** confirms, **Esc** keeps them |
| **x / D** | Review missing directories, then review all eligible branches for pruning |
| **X** | Review closed history on all hosts. **a** toggles all confirmed closed panes, **y** deletes the selection and **Esc** cancels |
| **v** | Browse old directory notes. **n** copies one to this tab, **m** attaches a copy to the prior selection |
| **Page Up / Page Down** | Scroll text |
| **r / ? / q** | Refresh, help or quit |

When jumping to a specific prompt, **Enter** looks for the original text on the destination host, even when the preview shows a summary. For ordinary Rex scrollback it uses the matching screen row. For a recognized full-screen Codex or Claude conversation it tries up to 24 Page Up or Page Down steps, checking the visible text along the way. It never types the prompt or submits input. A missing, repeated or truncated prompt may only open the pane. Recovered conversations open at the harness's default position.

Moved panes stay gray in their original tab. Use Global to follow them. When a pane closes and its directory still exists, press **Enter** on the closed conversation, contacted agent or prompt in any scope. **y** requests the saved conversation by ID and **f** opens a fresh shell in that directory. Use **l** to browse the history without resuming. Recovery reuses surviving Rex containers and creates only what the selected conversation needs. The harness must still have that conversation. Recovery passes its ID to the harness and never replays the original prompt. A standalone note has no agent conversation.

### Cleaning up closed panes

**Automatic cleanup** runs when the dashboard opens or refreshes. God removes prompts and notes only when the owning host confirms that the Rex pane has closed and the saved directory is missing. An existing folder, a permission error or an uncertain pane lookup prevents automatic removal. Moved, minimized and recovered panes stay live.

**X** opens a review across all enrolled hosts, regardless of the current filter. The default selection includes confirmed closed panes in main Git checkouts and any with missing directories. Existing linked worktrees and other folders are kept by default. Press **a** in the review to include every confirmed closed pane, even when the default selection is empty. Press **a** again to restore the default. Check the prompt and note counts, then press **y** to delete or **Esc** to cancel. Every review starts with the default selection.

**x** shows missing directories. **D** reviews eligible missing branches, skipping branches with a live pane or an unverified directory.

Cleanup affects only God history. Files, worktrees, harness transcripts and original directory notebooks stay untouched. Surviving children keep their sender and lose the link to a deleted parent. God checks again before deleting and waits for all enrolled hosts to be online. Cross-host writes are independent. If one fails, refresh and review the remaining records.

## Install

Use Go 1.22 or later. Inside a Rex terminal, run these commands from the God checkout on your main machine.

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

Installation adds two Rex actions, the keyboard shortcut, the `god` and `god-send` skills and six adapters. It merges hooks with existing settings. Check the new **UserPromptSubmit** command in Codex's `/hooks` review before trusting it. Start fresh harness sessions to load the adapters. Run `god-notes install` again after updating the binary or changing harness versions.

| Harness | Adapter |
| --- | --- |
| Codex | `$CODEX_HOME/hooks.json` or `~/.codex/hooks.json` |
| Claude Code | `~/.claude/settings.json` |
| Antigravity | `~/.gemini/config/hooks.json` |
| Pi / OMP | `~/.pi/agent/extensions/god-notes.js` and `~/.omp/agent/extensions/god-notes.js` |
| OpenCode | `~/.config/opencode/plugins/god-notes.js` |

Capture requires a Rex block in the hook environment. For OpenCode v2, launch with `opencode --standalone` for a server tied to the invoking pane. A shared or detached server may lack the right pane identity. Only new submissions exposed by harness hooks are captured. A native subagent that emits no input event cannot be traced through that hook.

If **p** identifies a running harness with no captured prompts, check that the hook is enabled. For an agent started before installation, restart the harness and resume the conversation. In Codex, review the God command under `/hooks` and use `codex resume` from the shell. The next submission should appear in the pane. God does not import old transcripts.

### Install on Rex remotes

Local installation only changes the local account. To set up other machines, use the installed command from your main machine. Each target must already be reachable by a Rex label. Use only accounts you trust with your prompts and dashboard actions.

```sh
god-notes install-remote                         # List available labels
god-notes install-remote --dry-run --all         # Preview platforms and builds
god-notes install-remote build studio             # Install on two named hosts
god-notes install-remote --back laptop build      # Also enroll laptop on build
god-notes doctor                                 # Check the dashboard connections
```

Replace the example labels with yours. With the shell alias, `/god install-remote build` works too. Put options before the host names. **`--all` without `--dry-run` installs on every listed Rex host.** An empty server gets a temporary Rex session for the operation, including previews. The installer closes that session afterward.

The command verifies each Rex host ID, stages a matching binary, checks its SHA-256 and runs the local installer on the destination. It installs the Rex actions, shortcut, skills and six capture adapters. After the remote dashboard answers a test request, God saves its route on the main machine. Run the same command again to update a host. A failed target is reported separately.

For a different operating system or CPU, God builds locally from the checkout recorded by `god-notes install`. Use `--source /path/to/god` to choose another checkout. The remote needs Rex, with session execution and file copies enabled. Supported platforms are macOS, Linux and Windows on x86-64 and ARM64. Go is only needed on the build machine.

Use `--back LABEL` if the remote already has a Rex route to your main machine under that label. God checks the return host ID before installing. Existing routes are preserved. Additional peers and relay routes can be configured under [Hosts and storage](#hosts-and-storage).

Each account keeps its own history, logins and summary settings. Review the Codex hook on each new account and start fresh harness sessions. Add the shell alias there if desired.

## Ignore an agent

In Claude Code, Antigravity, Pi, OMP or OpenCode use `/god ignore`. In Codex CLI, type `$god ignore` and select the **god** skill. In a Rex shell, use `/god ignore` or `god-notes ignore`. Reload the harness after installing new skills.

| Command | Result |
| --- | --- |
| `ignore` | Toggle the current conversation and print the resulting state |
| `ignore status` | Report the state without changing anything |
| `ignore on` | Delete the conversation's dashboard history, linked subagent conversations and their annotations. Suppress subsequent capture |
| `ignore off` | Resume future capture. Previously deleted rows stay deleted |

Ignoring an agent is a destructive action. It leaves standalone notes, other conversations in the same pane, files and native agent transcripts alone. It cannot recall data already sent to a model. A child ignored through its parent stays ignored until the parent's rule is lifted. Independent rules remain in effect.

The CLI uses a supplied harness and conversation ID, the current Codex thread, or the latest top-level identity recorded by the hook in this Rex pane. With no identity it refuses the request. A bare toggle should be issued once. Use an explicit state when retrying after a host connection failure. Offline hosts cannot apply the change until you retry. Linked delegates are identified through tracked sends and harness parent metadata. An unrelated-looking terminal paste has no traceable parent.

Ignore rules store fingerprints of the host, harness and conversation and of removed node IDs. Enrolled hosts exchange these fingerprints to find further descendants. A new conversation in the same block gets its own state.

## Codex summaries

Each receiving host uses its own Codex CLI login. Use `/god auth status` to check it, `/god auth login` to sign in locally or `/god auth device` for a device flow. These commands use the existing Codex login on that host. The dashboard stores no login credentials.

Run `/god config` to see the local file path and values. To enable automatic summaries for new prompts, run this on each participating machine, replacing the model with one available to your account.

```sh
/god config --summaries=true --model MODEL_NAME --effort low --min-chars 120
/god config --summaries=false
```

Automatic summaries start disabled on a fresh installation. The empty model name uses the Codex CLI default. The default effort is low. The optional minimum length lets short prompts stay verbatim. An enabled host sends eligible original prompt text to its Codex service. This uses the account's allowance. Notes and ignored prompts are excluded. To process historical entries explicitly, run `/god summaries backfill`. Use `/god summaries retry` for failed entries.

**Space** toggles between a concise summary and the full prompt. The choice stays in effect across nodes, scopes and refreshes until you toggle again or quit the dashboard. Entries without a summary display the original without changing that choice. The original stays available while the background worker runs and if summarization fails. The worker passes prompt text as JSON over stdin, starts a read-only ephemeral Codex run in a temporary directory with shell, hooks, plugins, apps, web search and delegation disabled, and accepts only a structured short answer. It never evaluates the answer. Deleting an entry while its summary is running prevents the result from restoring it.

## Rex logos

On macOS the installer reads the six logo masks from the installed Rex application into `icons.json` in the dashboard data directory. To use the same artwork on other hosts, copy that file into their dashboard data directories. The dashboard renders the logos with Kitty graphics and falls back to colored symbols when artwork is unavailable. No other dashboard is required.

## Tracked handoffs

Use `god-notes here` in the sending pane to list prompt IDs, newest first. Check that the target pane is ready for input, then submit once through Rex.

```sh
god-notes send PARENT_ID HOST BLOCK_ID < prompt.txt
god-notes complete ENTRY_ID [HOST]
god-notes reopen ENTRY_ID [HOST]
```

The receiver matches the target block and prompt digest for two minutes. A tracking ID confirms submission to Rex. The receiving hook creates the child entry. Direct terminal pastes and ordinary Rex sends can look identical to typing. Use a tracked send to preserve the parent, or correct the sender with **s**. Conversation hints from harnesses can also link a child to the most recent matching parent prompt.

### Pane launches

God recognizes the timestamped `.lane/brief-…` launch instruction and the Poteto worker kickoff from their message formats alone. It never opens those files or requires the launcher to be installed. If there is no verified sender, the opening request appears under **All inputs** with **?**. To correct a misclassified conversation, open its first request in History and press **s** then **m** for your own request, or **s** then **p** to link it to its parent.

When a Pstack worker starts in Rex with the standard brief prompt, the receiving hook checks its temporary launch metadata. It verifies the worker pane and uses the latest captured prompt on the parent block at launch time. Explicit tracked sends take priority. The hook accepts the default or configured metadata directory and custom directories under your home. It never opens the brief or runs the launcher. A retry after cleanup can reuse a verified link for the same run, block and conversation. No Pstack installation is required.

Claude agent messages and task notifications share the input hook with typed prompts. They appear in **All inputs** as Claude and system events respectively. Run `god-notes repair-senders` on a host to preview corrections to untouched history, then add `--apply` to save them. Edited entries, notes and existing links are preserved.

A worker without verified launch metadata appears under All inputs with an unknown sender. If the parent agent started before hook installation, restart or resume it to capture future prompts. Use **s** then **p** to correct a link when the original prompt exists.

## Hosts and storage

Each host keeps its own plain-text JSON history under `$XDG_DATA_HOME/god`, defaulting to `~/.local/share/god`. Prompts can contain private information. Use `god-notes pause` and `god-notes unpause` to control local capture. Back up the directory to preserve history before [automatic or manual cleanup](#cleaning-up-closed-panes).

The installer records the local Rex host ID in `hosts.json`. For manual enrollment, give each host a distinct `Local.Name` and add the other hosts to its `Peers` list. Preserve the generated program paths. Use the other machine's `Local.ID` and a route accepted by `rex -S` from this machine.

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
