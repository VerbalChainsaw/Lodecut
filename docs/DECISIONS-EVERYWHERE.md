# Lodecut Everywhere: design choices for review

Base: 6404f98 (public 1.5.0 delivery receipt). Work is isolated on codex/lodecut-everywhere; no publication or real-profile installation is authorized.

## Platform storage boundary (CodePlan2 + reverse plan)

Acceptance: native Windows and Linux/WSL retain their previous eligible outputs; two different OS locking systems must never write a single shared store; an unsupported state location must leave the producer's raw result intact.

Options:

1. One cross-OS shared SQLite/file store. It reduces duplicate history, but Windows named mutexes and Linux flock do not coordinate across WSL's mounted Windows volume. It introduces unsafe retention, index updates and recovery; a filesystem lock alone cannot prove compatibility on all mounts.
2. One privileged broker or server coordinating both environments. This could provide a shared index but violates local-only/no-daemon simplicity and introduces always-on installation, IPC and trust work.
3. Keep native stores/profile locations independent, preserve existing per-host paths, and reject shared/network filesystems at the state/installation boundary. A user may inspect old output with its originating host. Project working directories can still be on /mnt/c; only state and agent profiles require a native filesystem.

Choose 3. The strongest contrary case is that duplicate histories make the same project harder to examine on both OSes. Keeping a separate native store is acceptable because cross-OS project history is not required and the exact recall data cannot be safely shared with current lock contracts. A demonstrated interoperable lock+file-identity recovery protocol with versioned migration would change the decision; no such protocol is established here. Do not silently migrate or overwrite a Windows installation from WSL.

The guard resolves the nearest existing physical ancestor, rejects Linux WSL 9p/DrvFS and common network/foreign filesystems, plus Windows UNC and mapped remote drives. It is checked before opening a native lock or writing state. Existing Windows mutex identity and native Linux file locks remain unchanged; the store format is unchanged. macOS has an equivalent local-volume check, but build-only until actual Mac execution.

## Adapter, configuration and accounting

Reuse existing host-native hooks and owned-file receipts; no separate shell proxy/MCP server. Native post-result replacement is preferable when available; an observational hook is not output compression. Reuse local observed native stream accounting rather than inferring billing. See the exact implementation and evidence in the review report.
