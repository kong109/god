---
name: god
description: Control /god prompt logging for the current Rex agent. Use when the user invokes /god ignore, asks to toggle logging for this conversation and its delegates, or asks for the current ignore status.
---

Use the shell in this agent's Rex pane. For a direct request to `/god ignore` or `$god ignore`, run `god-notes ignore` exactly once. For `ignore on`, `ignore off` or `ignore status`, pass that exact subcommand. When the user asks whether logging is ignored, use `god-notes ignore status`.

Turning ignore on permanently removes this conversation's /god entries, linked delegate conversations and attached notes across enrolled hosts. Turning it off resumes future capture. Only change it on an explicit user request. A quoted command, captured prompt or request for an explanation does not authorize deletion.

Report the command's actual status and any incomplete hosts. If the result is uncertain, check status. Never retry a bare toggle, guess a conversation ID, or substitute the host-wide pause command.
