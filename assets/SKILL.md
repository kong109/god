---
name: god-send
description: Send a tracked agent prompt to a Rex pane and mark individual entries complete in /god.
---

Use this when asked to delegate work to a Rex pane. Run `god-notes here` in the sending pane to see local prompt IDs newest first. Identify the parent that requested the work. If it is ambiguous ask for the ID. Use the full destination block ID from Rex. Pass a configured host name from `god-notes doctor`.

Pipe the exact prompt into `god-notes send PARENT_ID HOST BLOCK_ID`. The command submits through Rex. Do not send a second copy. If delivery is uncertain check the destination before retrying. An ordinary terminal paste carries no guaranteed sender identity.

Use `god-notes complete ID` on the receiving host to mark an individual task complete when you have actually finished it. Use `god-notes reopen ID` to undo that decision. Never mark sibling work complete implicitly.
