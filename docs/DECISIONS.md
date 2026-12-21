# Decisions

The [Codex hook contract](https://learn.chatgpt.com/docs/hooks) supports a PreToolUse input rewrite. This preserves the normal tool result for JavaScript callers. A blocking post-tool hook can interrupt nested calls. A PowerShell profile override affects unrelated shells.

Version 1.1 replaces both Node startup paths with a single native adapter. We chose a short-lived executable over a background service to avoid a new process lifecycle and cross-session routing. One small Node shim supports already open v1.0 sessions until they reload hooks. The runtime ZIP includes the pinned RTK engine and both upstream license files.

PowerShell owns the original pipeline. The hook accepts a small set of literal forms and applies filtering only at the end. An early preview remains part of the original for recovery. Profile-owned SQLite entries keep retention independent of the shared RTK history without a second SQLite implementation.
