# recall-eval Phase 1 checkpoint — blocked

- Date: 2026-12-26 (UTC)
- Branch: `erickdevup/audit-recall-eval` (base `bf79f62`; pre-registration commit `8cc4592`)
- Harness binary SHA-256 (at run): `5f51092119af6a71bf84446e6f8468c881709099a1d055a6ccb61e95627f4777`
- Broken binary SHA-256: `ec6b783f743a6b01ed5987870c44b67d61022f0caaf7fcafbe2a39e190eb8bc5`
- Cache: `/tmp/opencode/openlore-bench/recall-eval` (ignored)

This note is evidence for an aborted Phase 1; `RunPhase1` only writes
`recall-eval-phase1.{json,md}` on success, so no generated Phase 1 report exists.

## What passed

- `verify`: 47/47 pinned files verified (dataset `huggingface/recall-eval` @
  `d2ae06c020a1e5b2ee07534b4ddc4b15ca4838aa`; published hits bucket revision
  `6b23ae37ecc075d8acb8c073`; 17 external parquet pins; README BM25 table).
- Published BM25 reproduction via `score.py` over pinned published hits matched
  the README table exactly on all 6 sets:

  | set | hit@1 | hit@5 | found@8 | MRR | questions | reply median chars |
  | --- | ---: | ---: | ---: | ---: | ---: | ---: |
  | funes-memory | 42 | 89 | 112 | 0.261 | 240 | 16317 |
  | sharegpt-en | 23 | 90 | 94 | 0.513 | 100 | 7904 |
  | sharegpt-zh | 13 | 79 | 85 | 0.403 | 100 | 3680 |
  | swe-chat-zh | 11 | 52 | 67 | 0.299 | 100 | 4314 |
  | swe-chat-pt | 10 | 23 | 28 | 0.444 | 36 | 20900 |
  | thomasmustier-pi-sessions | 27 | 51 | 58 | 0.369 | 100 | 17254 |

- Local `baseline.py --sets funes-memory sharegpt-en --rerankers` produced hits
  byte-identical to published (`6c316878…` and `e15b9aa6…`) and same scores.

## Blocker: system B (and C's shared Search path) on funes-memory

Exact error (Phase 1 log, `funes-memory`, repeat 1, question `q011`):

```text
recall-eval phase1: recall-eval: search question q011: sqlite: get sources for memories: SQL logic error: too many SQL variables (1)
```

- `q011`: `"On a Mac, how did the LTO variants compare for funes's release build?"`
- Code path: `Store.Search` → `lexicalCandidates` → `searchMemoryItems`
  (`internal/infra/sqlite/memory_service.go:802`, all matching memory ids
  collected with no SQL LIMIT) → `sourcesByMemoryIDs`
  (`internal/infra/sqlite/memory_service.go:905`) builds one `?` placeholder
  per id; query error returned at `internal/infra/sqlite/memory_service.go:926`.
- Independent FTS5 count over the extracted funes-memory texts: 33,398 messages
  match the OR query for `q011`; modernc SQLite compile-time
  `MAX_VARIABLE_NUMBER=32766`, bank has 38,703 messages.
- Affected: B on `funes-memory` (observed); C hybrid by construction (calls the
  same lexical branch first); any query matching >32766 memories in a set bank.
  Broken build is unaffected (returns empty before this path).
- Because `RunPhase1` aborts on the first run error, B/broken runs on the other
  5 sets were not executed by the official command.
- Allowed edit surfaces (`internal/bench/recall-eval/**`,
  `docs/design/evals/auditions/recall-eval.md`) exclude the engine fix; working
  around it in the adapter would violate the pre-registered mapping (verbatim
  query, no tag filter, one shared bank). No engine code was modified.

Exploratory (dev-only, pre-final adapter) runs: `sharegpt-en` B scored
`hit@1=24, hit@5=89, found@8=93, MRR=0.511` (median chars 8056.5); broken
scored `0/0/0/0.000`; `score.py` accepted both.

## C-hybrid 200-message probe (incomplete, killed)

- Command started 2026-12-26 12:01 EST (17:01 UTC); killed at 12:11 EST
  (17:11 UTC; elapsed 10m28s) after only **7/200** messages were ingested (`select count(*) from memories`
  on the scratch probe DB; scratch WAL last modified 12:03).
- Observed rate `<0.012 msg/s` (7 / ~628s) → projected **>~3.5M s (~970 h) per
  repeat** for 38,703 funes-memory messages; cap is 45 min/repeat.
- Partial log (`/tmp/opencode/recall-eval/probe.log`): one GoMLX fallback:
  `GoMLX: dynamic execution failed for model "main_graph"; retrying with
  concrete input shapes: ... axis #1 is dynamic for one operand, and the other
  is not 1 for BinaryOp (Add) ...`. The 8th funes-memory message is 33,116
  chars (first 200 max 33,116, avg 1,708). Host load average ~10.8.
- No probe report JSON/MD was emitted; no C run was started. Phase 2 not run.
