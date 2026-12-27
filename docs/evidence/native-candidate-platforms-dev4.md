# Native Dev.4 candidate qualification, 2026-12-27

This qualifies the unpublished 1.6.3-dev.4 candidate on real host architectures, without changing the installed or published 1.6.2. The native Go source, frozen producer corpus, Unix package builder, and black-box verification programs were unchanged from 3525c78108c15db83e4cf444a6de9d0e99297f13 through the tested revisions. Standard public GitHub runners, no paid inference, no release or tag publication, no provider login. The prior Windows x64 and native WSL Dev.4 receipts are retained.

| Native architecture | Candidate binary SHA-256 | Actual verified result |
|---|---|---|
| Linux ARM64 | 339cd6bc8c368552cccf1c7086eddb67bdabad9298c4a1009b3f97d76a7e92bd | 25/25 archive and lifecycle checks, frozen source/JSON/compound routes passed |
| macOS ARM64 | 519b28c970c6fcbbfc57629ee52c0af55ccf41a8d5d82ac588faaaac649746d1 | 25/25 archive and lifecycle checks, frozen routes passed |
| macOS Intel | 51133f98b99c4ebde7c76f7ef37619fe04d1fd03ecd717551424bfcf52bef8d7 | 25/25 archive and lifecycle checks; exact same binary hash in focused frozen-route retest, passed |
| Windows ARM64 | dbc1866b1c072977eb546e1bf16ccb2206dbb3a21a7e3659b4a5ca2e0d579575 | Actual ARM64 OS/shell/Go, machine 0xaa64; 19/19 native black-box cases, frozen routes passed; subsequent managed Core ZIP used the identical binary and passed actual extracted install/use/remove |
| Windows x64, local | 6ffc6e5fbac743131e31e0b90a06fd7086a0a4e2043d7e158351e51c51dc4668 | Same executable as optional installed Dev.4; new architecture and Core ZIP smoke, Full package and installer regression passed |

Exact frozen corpus, public source and Git history (bytes, not provider tokens; path length differs across hosts):

| Native host | Search raw / first view | JSON history raw / first page | Compound raw / first view |
|---|---:|---:|---:|
| Linux ARM64 | 3954 / 1717 | 15359 / 3568 | 12454 / 403 |
| macOS ARM64 | 5538 / 1762 | 15359 / 3570 | 14038 / 448 |
| macOS Intel | 5538 / 1762 | 15359 / 3570 | 14038 / 448 |
| Windows ARM64 | 5106 / 1741 | 15359 / 3534 | 13644 / 419 |

All four frozen runs reconstructed every JSON value and original row order, recovered withheld later facts and tail lines exactly, verified byte-exact retained outputs, and preserved failure/raw controls. These are first-view byte counts; full retrieval and invocation overhead still matter.

## Windows ARM managed support

The old Windows build refused non-amd64, package mislabeled every archive x64, and PowerShell managed installer refused non-x64. Native standalone was qualified first. A single shared PE architecture reader now ties the native Go build, zip label, and installer to the OS architecture; Core x64 and ARM64 require matching machine type. Full and its pinned legacy engine remain x64-only. Wrong architecture and malformed PE are rejected before installation state changes. Uninstall does not require an available source executable.

On native ARM64 the Core archive at tested commit b9c472d had SHA-256 a2253c1d37bd94e90635bc384f8a53c7a14e43ce2560c284133b3f6758927956. Extracted executable matched its exact source hash. Disposable Codex profile: the normal installer generated hooks, reinstallation was byte-idempotent, a real Node producer passed through its emitted PowerShell hook, successful and failed output and exact recall validated, and uninstall removed only owned files/hooks while preserving unrelated data. Negative tests refused amd64 and malformed PE without creating/changing a profile. The actual ARM64 Core installer is thus verified; this is not proof that an authenticated ARM64 Codex or Claude application has activated the hook.

Local x64 architecture/installer tests used candidate Core zip SHA-256 1cfcd5334ec331a48e689146b9d846a3029dd5025b12d34b4da38ea1b245f10a; Full zip aa73714a3cb0006ae6cc11d58a30ccf4467a74616b123deabe9ea0bdb374c610. Existing Full installer tests including cmd/PowerShell, legacy migration, locked-file rollback, concurrent external hook edits and unrelated configuration passed. No real profiles were changed. Documentation-only changes after these archive checks alter archive bytes; final release packaging must generate its own sidecars.

## Reproducible receipts

- [Original native run 52145022067](https://github.com/VerbalChainsaw/Lodecut/actions/runs/52145022067), source 7ba50fe: Linux ARM and Mac ARM successful; Mac Intel archive and all 25 lifecycle checks passed. The Intel frozen step sat in Homebrew dependency installation and was cancelled rather than repeat unrelated passed checks; the first Windows ARM job built native successfully but failed before tests because CertUtil's upstream ripgrep checksum file was not GNU format.
- [Focused Windows ARM standalone 52145334669](https://github.com/VerbalChainsaw/Lodecut/actions/runs/52145334669), source b384fa5: matching upstream asset and checksum digest fixed provisioning; 19/19 native cases and frozen target checks passed.
- [Focused Windows ARM Core lifecycle 52145805890](https://github.com/VerbalChainsaw/Lodecut/actions/runs/52145805890), source b9c472d: independent PE check, archive digest, plan, architecture mismatch, exact installed payload, idempotency, real hook producer and removal passed. Same native binary digest as standalone. No test rerun for unchanged core.
- [Focused Mac Intel 52145981532](https://github.com/VerbalChainsaw/Lodecut/actions/runs/52145981532), source 0679968: direct digest-pinned upstream ripgrep archive instead of Homebrew updates, exact same candidate binary hash as first run, frozen target checks passed.

These runs deliberately distinguish published-download checking, scratch-home managed lifecycle, native binary architecture, and actual provider activation. The existing workflow uses free standard public runners, manual selection for candidate checks, bounded timeouts, no artifact publication and read-only contents. The stable release and installed hooks remain untouched; fresh matched native model billing/usage comparison and normal public candidate promotion still remain separate.
