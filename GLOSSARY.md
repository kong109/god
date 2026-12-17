# Dashboard terms

- **Prompt** — A request submitted to a harness. _Avoid_ calling replies or keystrokes prompts.
- **Handoff** — A request one agent sends to another. A tracked send identifies the prompt that prompted the delegation. _Avoid_ inferring a handoff from two similar timestamps.
- **Conversation** — One agent thread, including its later prompts. _Avoid_ calling it a Rex session.
- **Note** — Editable text written for a conversation, independently in a pane, or attached to an exact entry. _Avoid_ using note for a captured prompt.
- **Pane** — A Rex block. _Avoid_ tab.
- **Tab** — A Rex window containing panes. _Avoid_ session.
- **Global** — The combined history on enrolled, reachable hosts. _Avoid_ implying every machine is online.
- **Complete** — Work explicitly marked finished by a person or agent, independently of related entries. _Avoid_ closed or offline.
- **Recovery** — Resuming a saved conversation in a replacement pane. _Avoid_ replay.
- **Pruning** — Removing God history for closed panes. Automatic pruning requires a confirmed missing directory. Broader cleanup requires a review and confirmation.
