# Phase 5: typed selected structured rows on real public Git evidence

Candidate source a4de4af from the preceding research. Actual Git history at public pin fbe561acb84bd1fa76ad6e73ac177630a47ae729, 90 non-merge commits requested, **696 actual file change records**, fields commit/date/subject/path/added/deleted. Corpus SHA256 c999ae832078f7d4b9698672a69df2059d67a06627118f922b92e9803036d1a9. Same exact normalized bytes across native Windows and WSL Linux. This is not the synthetic repeated rows used in the earlier benchmark. No private corpus or model call.

New explicit `lodecut recall HASH --rows FIELD VALUE [VALUE ...]`. Selects exact decoded string equality in a supported ordered structured result. Request-order hit counts including duplicates/absence, original ordinals, all fields and original semantic JSON values, null vs missing, large integers, nested values and literal @0/-. The model/human-readable matrix uses existing dictionary rules with explicit reference legend. Original full recovery remains available by the supplied exact hash; no additional object or producer execution. Unknown field/unsupported input fails loudly; default machine output and prior raw modes unchanged. No hidden row cap beyond existing input/selection bounds; no partial result on failure.

The initial preview is the existing pages preview with hidden groups chosen after observation. This benchmark charges **late retrieval stage** including actual argv, not claims of whole agent-task savings. Exact independently decoded all rows, indexes and counts. Compared native Lodecut grep, plain Python compact column matrix, and actual stock compact dictionary query (integer references in string-only columns); all stock arms read the captured original file without regenerating Git output.

| Selected real rows | Win --rows | Win raw grep | Win stock columns | Win stronger stock dictionary |
|---|---:|---:|---:|---:|
| 16 (4 commits) | 589 | 957 | 933 | 555 |
| 49 (8 commits) | 1,338 | 2,708 | 2,360 | 1,271 |
| 110 (16 commits) | 2,656 | 5,914 | 4,964 | 2,525 |
| Total o200k proxy tokens incl argv | **4,583** | 9,579 | 8,257 | **4,351** |

Windows selected mode saves 52.15% vs current raw grep, 44.50% vs plain stock columns, but stock dictionary still wins by 232 proxy tokens (candidate +5.33%). Native Linux similarly 10,771 bytes vs raw grep 32,642, stock columns 25,651, optimized dictionary 9,891 (candidate +8.90%). Strong stock is fair; no universal superiority. Benefits are typed exact selection, original identity, automatic recovery, no bespoke stock script. Initial Lodecut preview (1423 proxy tokens Windows, 3833 bytes Linux) is separate; no claimed savings over an already-known direct query.

Actual Windows/WSL 3/3 each, 175 independently verified selected rows per host across groups, absent controls, exact full retained source. Synthetic independent array case passed duplicate matches, missing/null/literal dash/@0/large integer, escaped Unicode, unknown field and exact original. Baseline test failed unknown --rows before implementation. Final broader regression recorded in Phase 6. [Windows](research-economy-phase5-20261228/selected-win-final.json), [Linux](research-economy-phase5-20261228/selected-linux-final.json), [test](../../tests/research-selected-rows.py), [best stock dictionary](../../tests/research-stock-dictionary.py). The phase 5 executable was built before --lookup; selectedRowsRecall source is unchanged in final candidate a4de4af. User active runtime remains 1.6.3.

Next: local model decoding and target-specific lookup. Deterministic exact representation does not establish model accuracy.
