# Phase 4: actual native disposable Agent profile qualification

After Phase 3, used installed DSH 0.3.0-rc.4 SDK, actual AgentLoop, session persistence, native registry and shell/filesystem/search plugins. All in an isolated temporary home with no credentials, external network, user profile edits or model calls. Bound an in-process mocked Messages transport using deepseek-flash shape and a valid tool-call/answer stream. Two genuine native Agent instances were created (full *fixture* seven real registered tools, restricted two). The scoped restriction is applied in the actual Agent setup before the first captured model header, not by deleting plugins globally.

| Actual native fixture | Registry tools | First native request header tools | Actual serialized schema bytes |
|---|---:|---:|---:|
| Full fixture (shell, filesystem, search) | 7 | 7 | 5,558 |
| Scoped shell/read profile | 2 | 2 | 2,336 |

**57.97% reduction** in schema wire bytes for this fixture. Each actual native loop executed two mock wire requests, with one real PowerShell tool call against an isolated file. The result was exact in the *next actual request*. The unchanged schema was recorded once in the session header and reused across the second request; inspected both wire tool lists. Restricted agent denied an explicitly attempted unavailable write, created no file; global write capability remained registered. Disposal verified. No live provider inference or billing. This is not the user's 222-tool Full profile and does not prove the authenticated route negotiates deferral; historical 222-tool measurement remains separate.

The first test exposed a cleanup assertion and another exposed the header's real reuse semantics; corrected the test using installed runtime contract, not by weakening admitted-tool or result checks. The exact disposable failed fixture was removed. No persistent service was started. [Receipt](research-economy-phase4-20261228/native-profile.json); [reproduction](../../tests/research-dsh-native-profile.mjs). Phase 2 proved native serializer addition/defer behavior through mock transport; this phase closes the actual native registry/AgentLoop admission boundary, not provider quality. Next: native matched real-model A/B only with explicit finite approval, and candidate exact structured retrieval.
