---
description: Toggle /god logging for this OpenCode conversation and its delegates
---

The user invoked the /god control command with arguments `$ARGUMENTS`. Only accept `ignore`, `ignore on`, `ignore off` or `ignore status`. For any other arguments, show usage without running anything.

Run the selected `god-notes ignore` command once with the requested optional state followed by `--harness opencode`. A bare toggle turns ignore on or off. Turning it on permanently removes this conversation and linked descendants from the dashboard. Report the command's exact status and errors. Never retry a bare toggle.
