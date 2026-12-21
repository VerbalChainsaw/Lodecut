# Decisions

The [Codex hook contract](https://learn.chatgpt.com/docs/hooks) supports a PreToolUse input rewrite. Use it to preserve the normal shell result for JavaScript callers. A blocking PostToolUse hook can interrupt nested calls. A PowerShell profile override would affect unrelated shells. An instruction-only skill depends on the model deciding to invoke it.

Use a user-level hook plus skill and a self-contained Windows ZIP. The pinned executable avoids a live DSH dependency. Keep executable and license payloads together in release artifacts and hydrate from the verified npm archive for source builds. Scope to Windows x64 until another shell has dedicated quoting and status tests.
