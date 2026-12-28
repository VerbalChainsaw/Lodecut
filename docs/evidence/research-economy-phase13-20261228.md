# Next major tranche: native DeepSeek file/search scope and exact visible-context accounting

Candidate source **757bd24f1de638e2496e754fe9a37afddc114759**. User shared RTK Workbench session with 118 file/search skips. The issue is not a compressor failure by itself: the installed native Workbench uses the scope guard deliberately. This tranche measures the actual native boundary, makes skip volume visible without altering source, and proves the exact stock-targeted workflow using the user's installed SDK and Workbench in a separate disposable runtime. No paid/model invocation, no active profile changes, no persistent daemon, no stable promotion.

## 1. Root cause verified in actual installed Workbench

Read installed `dsh-rtk-workbench/lib/index.js` (actual profile package, bundled RTK 1.3.0):
- `createCompressLayer` around 1790–1826 calculates scope before size. A file/path/pattern result generally is not admitted with `compressFileTools:false` (default), unless its shape is read (JSON/lockfiles). It reports `scope` for that bypass. The visible "file/search" label therefore includes reads and searches of any size; counting only skip events cannot estimate their byte cost. Do not change this to compress all source code.
- `recordSkipped` around 2770–2783 records a counter/recent timestamp/tool/reason, not length. `lifetime.record` is called on compress or rewrite/fallback/guard events, not the skip. Its flush checks a dirty flag. A skip-only session can have valid live UI numbers and **no persisted stats file**, verified below. Do not treat an absent prior stats row as no activity.
- The compression path passes `text.length` as bytes/threshold (JavaScript UTF-16 code units, not UTF-8), so reported B is not necessarily exact on non-ASCII data. No attempt to rewrite user's Workbench source; candidate observer measures finalized UTF-8 text bytes using Buffer.byteLength.
- Exact-machine output, failure and other downstream transforms are separate guards. The 118 scope skips may be tiny or huge; the UI report gives no per-skip byte count. The exact supplied current session journal was not located under the local DSH home or known profile session roots; the known local web/naked ports were not listening at final check. We did not restart the host or infer the user's actual traffic from a separate old file.

## 2. New native observation-only overlay

```text
lodecut setup dsh prepare OUTPUT_DIRECTORY
```

Now generates three immutable files in a new directory: existing native module, normal shell-compression patch, and **lodecut-dsh-observe.patch.yml**. Choose one patch only. To collect actual data alongside the existing RTK Workbench, use the observation-only patch through the normal DSH loader in a Director-selected profile:

```text
dsh --profile PROFILE --patch "OUTPUT_DIRECTORY/lodecut-dsh-observe.patch.yml"
lodecut savings --app dsh --opportunities
```

Explicit `observeOnly:true` means no shell rewriting or compression from Lodecut, no additional model-visible tool schemas, no system-prompt insertion. Exactly one native overlay allowed. The regular compression patch still abstains on a mounted Workbench and duplicate Lodecut entries. Both optional modes allow metadata-only read/grep/glob observation where admitted. In observation-only mode coexistence with an actual Workbench is intentional because Lodecut never transforms anything. Existing profile is not altered by setup.

At frozen `tools/result` boundary, send only tool allowlist name, ephemeral call/session attribution to existing hashed ledger, project folder for hash, success/failure and visible UTF-8 byte count (no file path argument, pattern, command, source content, output, or query text). Scope is local top-level read/grep/glob; other cases remain unmeasured. Successfully finalized one-text-block output is measured even when a native result is a window/cap: it is **visible text**, not full file bytes or pre-Workbench original. All these rows are neutral `raw==view` for Lodecut; they never claim Workbench or Lodecut compression savings. Failed/unmeasurable results excluded as unknown. Existing result identity deduplication, ledger bounds, tool receipt safety and user-config preservation reused. Native project attribution uses current working-directory service when available, otherwise initial session header, not file arguments. Hook child finite timeout, no daemon; asynchronous final receipt is best effort on abrupt host termination.

The new `dsh_read_context`, `dsh_grep_context`, `dsh_glob_context` opportunity rows show the actual visible byte volume. The command explicitly labels their special boundary semantics (original=view is neutral, not source bytes). Do not sum this with Workbench lifetime saved tokens to claim bill reduction.

## 3. Actual native SDK + actual installed Workbench matched task

Native DSH rc.4 AgentLoop, actual registered read/grep/glob, actual installed Workbench plugin loaded by Cordis using copied bundled RTK 1.3.0 binary and temporary isolated DSH_HOME, real local files and native ripgrep. Exact same task (find unique marker on line 8, its matching record, and exact filename); all 3 native tools called in one assistant tool round. Fake Flash-shaped transport only accepts synthetic .invalid endpoint in-process; no provider auth, no actual model generation. Native `/rtk stats --json` human command reads plugin's real in-memory stats with no model call. Compared actual definitive finalized tool results and actual serialized provider request body reaching fixture transport.

| Native tool | Broad visible UTF-8 bytes | Targeted visible UTF-8 bytes |
|---|---:|---:|
| read (400 rows vs one known line) | 30,466 | 270 |
| grep (broad pattern vs exact known marker) | 20,287 | 124 |
| glob (31 matches vs exact filename) | 637 | 17 |
| total | **51,390** | **411** |

**99.20% less visible text**, same three verified requested facts in both native frozen values and text received through the next actual request. No additional lookup/model rounds. Workbench actually reports three scope skips for each arm, zero compressions. Thus **identical skip counts hide radically different context costs**; turning on generic file compression is the wrong first response. Choose direct native read offset/limit, targeted grep and glob filters when the requested facts are known; for unknown exploration use bounded discovery and exact subsequent reads, not truncated reconstruction of source code.

| Actual serialized fixture wire | Broad bytes | Targeted bytes |
|---|---:|---:|
| Request 1 | 2,885 | 2,885 |
| Request 2 | 55,920 | 4,258 |
| two-request total | **58,805** | **7,143** |

87.85% fewer actual serialized request bytes on this three-tool fixture profile with the same number of rounds and schemas (1,900 bytes). This is a wire-byte measurement, not provider-native tokens or pricing. The historical 222-tool Full profile is much larger; these exact percentages cannot be projected to it. The provider transport is mocked, not authenticated Flash. Native tool facts were independently verified; no claim of model reasoning accuracy.

Observation-only output noninterference: third matched targeted native stock arm disabled the observer, keeping Workbench and exact same source/permissions. All three final native text blocks exactly equal the observed arm and actual request byte counts equal [2885,4258]; no new Lodecut ledger receipt. Measured wall time on one narrow turn 275ms observer vs 268ms without, not a general latency claim. Actual failed native read preserved failure and recorded one unknown host_failure, no fictional bytes. Six success events measured exactly, neutral fields with actual per-tool totals 30,736 read, 20,411 grep, 654 glob. No raw fixture marker or filename persisted in Lodecut numeric ledger. The skip-only Workbench aggregate file absent after disposal despite actual command verified scope skips (matches source dirty logic). All disposable runtime artifacts removed; no residual RTK or Lodecut test process observed. [Final native receipt](research-economy-phase13-20261228/native-context-final.json).

## 4. Regression and next action

Actual Windows normal shell overlay regression before any profile adoption: 12,130→8,216 native final shell bytes, exact original recovered, exit 7, clipped and machine controls raw, explicit optout raw, mounted Workbench conflict raw, disabled conflict compression. Full recall cost 12,199 including args/bytes on matched receipt resulted in negative net; transparent accounting, no false savings claim. [Shell receipt](research-economy-phase13-20261228/shell-regression.txt). Focused Windows Go tests and native WSL Go binary (3 each) including metadata-only invalid tool/raw payload, duplicate receipt, unknown failure, immutable overlay and portable savings; go vet Windows passed. Native DSH SDK only Windows currently; Linux host Go qualification is not native DSH host. Final Windows binary SHA256 930a21bfaf1e69368b465233f16215372b2a6f381080182f579218228e02df0e.

Reproduce native test `node tests/research-dsh-visible-context.mjs SDK_ROOT LODECUT_BINARY WORKBENCH_MODULE RTK_BINARY REPORT`. Actual installed SDK and Workbench files only, copied rtk and disposable config/state. Early fixture cleanup error preserved and resolved, Agent setup callback returned non-commit object (fixed), finalized observer initially lacked project attribution due optional service scope/aborted signal (header fallback and finalized no abort signal repaired), skip-only persistence assumption corrected by using actual human stats command. Final native proof above verifies all affected paths. No personal source/logs or credentials exported.

Next: with explicit Director authorization select a real disposable or active profile launch using the observation-only patch, preserve existing Workbench, collect actual local read/search volume on a representative session and compare full-session model input/cached/uncached/rounds/quality. The user’s current production 118 skips are **not** measured retroactively. Use Flash-only native authenticated route for paid trials only with explicit finite authorization. No unnecessary provider retries or unapproved charges. This is prepared candidate, not installed active runtime.
