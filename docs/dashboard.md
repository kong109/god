# Rex dashboard decisions

The standalone dashboard uses its own hooks for Codex, Antigravity, Claude Code, Pi, OMP and OpenCode. It has no dependency on another dashboard. The first deployment covers four user accounts. Capture new submissions inside Rex, preserve older directory notebooks and leave native transcripts alone.

- Start with conversations the user initiated and independent notes across hosts. The first recorded request establishes ownership even when a later prompt or note arrives in a different pane or tab. A system notification does not establish ownership. All inputs includes unverified launches, and a delegated pane with no personal prompts shows incoming work.
- Show sender, time and receiver. Leave the sender space empty for a personal prompt. Mark ambiguous sources and allow corrections. A tracked send through Rex links the request to its parent.
- Keep a menu for each selected conversation. List Prompts and Notes above its distinct contacted agents. Selecting a contacted agent opens another menu. Avoid repeating ancestors on the same path. The content pane shows the selected list, newest first. Conversation notes belong to the agent and annotations retain their exact parent ID.
- Active entries stay active until explicitly completed. People and agents can update an individual entry. Completion is reversible and independent of pane lifetime.
- Gray rows in the original tab preserve moved or closed history. Global can jump to a moved pane or recover an exact conversation and its missing Rex containers. Leave other conversations closed.
- A verified missing directory offers review or deletion. Review missing worktrees together. Check again, separate live or unverified descendants and confirm branch deletion. Never delete worktrees, native conversations or running panes.
- **X** reviews closed blocks globally. Require explicit absence from Rex on the owning host and a missing directory or primary Git checkout. Retain existing linked worktrees. Recheck the selection before deleting. Keep surviving children and clear their links to deleted parents.
- **Space** sets the preview for the open dashboard. Moving across entries and branches keeps the choice. Entries without a summary always display their original text.
- **Enter** focuses a live block first and tries to locate the original prompt in its history. Keep the jump successful if scrolling is unavailable. Only use page navigation in a known active full-screen Codex or Claude thread.
