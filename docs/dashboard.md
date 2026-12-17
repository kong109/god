# Rex dashboard decisions

The standalone dashboard uses its own hooks for Codex, Antigravity, Claude Code, Pi, OMP and OpenCode. It has no dependency on another dashboard. The first deployment covers four user accounts. Capture new submissions inside Rex, preserve older directory notebooks and leave native transcripts alone.

- Start with conversations the user initiated and independent notes across hosts. The first recorded request establishes ownership even when a later prompt or note arrives in a different pane or tab. A system notification does not establish ownership. All inputs includes unverified launches, and a delegated pane with no personal prompts shows incoming work.
- Show sender, time and receiver. Leave the sender space empty for a personal prompt. Mark ambiguous sources and allow corrections. A tracked send through Rex links the request to its parent.
- Keep a menu for each selected conversation. List Prompts and Notes above its distinct contacted agents. Selecting a contacted agent opens another menu. Avoid repeating ancestors on the same path. The content pane shows the selected list, newest first. Conversation notes belong to the agent and annotations retain their exact parent ID.
- Active entries stay active until explicitly completed. People and agents can update an individual entry. Completion is reversible and independent of pane lifetime.
- Gray rows preserve moved or closed history. Global can jump to a moved pane. **Enter** can recover a closed agent in any scope if its saved directory and harness conversation still exist.
- The dashboard prunes history automatically on refresh when the owning host confirms both a closed pane and a missing directory. Wait for all hosts, recheck the selection and preserve surviving children. Never delete worktrees, native conversations or running panes.
- **X** reviews closed blocks globally. Select missing directories and primary Git checkouts by default. Inside the review **a** includes all confirmed closed panes. Only **y** applies the selection.
- **Space** sets the preview for the open dashboard. Moving across entries and branches keeps the choice. Entries without a summary always display their original text.
- **Enter** focuses a live block first and tries to locate the original prompt in its history. Keep the jump successful if scrolling is unavailable. Only use page navigation in a known active full-screen Codex or Claude thread.
