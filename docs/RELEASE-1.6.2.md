# Lodecut 1.6.2

This successor keeps the 1.6.1 release and memory intact. It adds an explicit reliable route for every shell-capable agent; automatic integration still depends on the host's native contract.

- **Universal command:** `lodecut run [--raw] [--] EXECUTABLE ARGS...` passes input and original arguments, separates stdout/stderr, preserves exit status, and reuses the bounded native process runner. Only complete profitable human stdout is folded into a recoverable view; failures, incomplete, private or structured/binary data stay raw. The owned drain has a bounded lifetime and does not kill the user's background producer.
- **Honest metrics:** standalone comparable stream bytes and selective/full recall costs use the existing local ledger; no paid model or hidden network service. Raw bypass has no retention or measured savings.
- **Guided setup:** `setup hosts --json` is machine-readable discovery, not proof of loaded hooks. `doctor --host HOST` fails when a particular intended installation is missing or mismatched. Global doctor preserves historical warnings. Blank Claude/JSON optional settings are interpreted the same way by setup and doctor, malformed JSON still refused.
- **Installation:** verify the platform archive and its SHA-256, extract to a durable native location; see [installation](INSTALLATION.md). For native integrations, preview, install the named host, verify the local receipt, review host trust and start a fresh session.

The five Core platforms are Windows x64, Linux x64/arm64 and macOS x64/arm64. Native host and packaging evidence must be distinguished from cross-compilation and actual model usage. [Completion plan and proof boundaries](COMPLETION-20261227.md). [1.6.1 release](RELEASE-1.6.1.md).
