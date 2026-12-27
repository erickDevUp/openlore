# recall-eval Phase 1 report

- Generated: `2026-12-26T18:36:26Z`
- Branch: `erickdevup/audit-recall-eval`
- Base commit: `bf79f6207be0841e5b1edb0b69e0416b8fa08a67`
- Engine commit: `630d45fb126f813734892ec310c3e8f0fca1a41b`
- Harness binary SHA-256: `aaf3427bb6d4b915cae75b98eea4742ee058ae16bd60e63c0c26cb3ff3e50074`
- Broken binary SHA-256: `f9105ac30b338ae2988705ad36d3f0f1f5ec8bd5fa5a94d5f605ae18d9f869fe`
- Broken build base commit: `bf79f6207be0841e5b1edb0b69e0416b8fa08a67`
- Broken patch: temporary retrieval-off patch in internal/infra/sqlite/memory_service.go (Search and SearchLexical return empty results), scratch copy of base bf79f62; never committed
- Cost: US$0 (local, retrieval-only, no paid APIs)
- Dataset: `huggingface/recall-eval` @ `d2ae06c020a1e5b2ee07534b4ddc4b15ca4838aa` (47 pinned files verified)
- Published hits: `huggingface/recall-eval-hits` @ `6b23ae37ecc075d8acb8c073`
- Legend: protocol=`retrieval-only (adapted: message-level; declared sets funes-memory + sharegpt-en)`; embedder=C/probe: ibm-granite/granite-embedding-97m-multilingual-r2 fp32 (onnx/model.onnx, dim 384, sha256 68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70); lexical-only B and broken retrieval-off: no embedding model loaded; tokens/query: Tokens returned per query estimated as chars/4 from the sum of returned top-8 message text runes (no JSON wrappers); reported mean / p50 / p95; shared bank: one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank; this adaptation uses one fresh shared bank per set/repeat/probe with record tags session_id/message/set/harness (see mapping)
- Gates: leaks=n/a (single shared bank, no forbidden-bank cases in this adaptation; no per-agent ACLs/keys/private scopes; leaks=0 is not measured by a cross-bank test); abstention=n/a (all queries are ranked retrieval; there are no expect_empty/abstention cases in recall-eval); as_of=n/a (no temporal-validity/as_of cases in recall-eval; the adapter never passes as_of); lineage=n/a (no supersession chains or derived/superseded memories in recall-eval; every record is a plain kind=message memory)

## Published BM25 reproduction (score.py over published hits)

All sets match the README table: **true**

| set | questions | hit@1 | hit@5 | found@8 | MRR | reply p50 chars | expected (hit@1/hit@5/found@8/MRR/p50) | match |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- | :---: |
| funes-memory | 240 | 42 | 89 | 112 | 0.261 | 16,317 | 42/89/112/0.261/16.3k | true |
| sharegpt-en | 100 | 23 | 90 | 94 | 0.513 | 7,904 | 23/90/94/0.513/7.9k | true |
| sharegpt-zh | 100 | 13 | 79 | 85 | 0.403 | 3,680 | 13/79/85/0.403/3.7k | true |
| swe-chat-zh | 100 | 11 | 52 | 67 | 0.299 | 4,314 | 11/52/67/0.299/4.3k | true |
| swe-chat-pt | 36 | 10 | 23 | 28 | 0.444 | 20,900 | 10/23/28/0.444/20.9k | true |
| thomasmustier-pi-sessions | 100 | 27 | 51 | 58 | 0.369 | 17,254 | 27/51/58/0.369/17.3k | true |

## Local baseline.py BM25 reproduction

- Status: `reproduced`
- Note: local baseline.py BM25 (--rerankers empty) scored with score.py matches the published BM25 table on the local sets

| set | hit@1 | hit@5 | found@8 | MRR | reply p50 chars | match published |
| --- | ---: | ---: | ---: | ---: | ---: | :---: |
| funes-memory | 42 | 89 | 112 | 0.261 | 16,317 | true |
| sharegpt-en | 23 | 90 | 94 | 0.513 | 7,904 | true |

## System runs

| system | set | repeat | questions | messages | ingest s | ingest msg/s | search p50 ms | search p95 ms | peak RSS MiB | DB MiB | hit@1 | hit@5 | found@8 | MRR | reply p50 chars | reply p95 chars | score.py ok |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: |
| B | sharegpt-en | 1 | 100 | 6738 | 9.89 | 681.51 | 168.46 | 240.42 | 67.4 | 35.26 | 24 | 89 | 93 | 0.511 | 8056.5 | 12967.0 | true |
| B | sharegpt-en | 2 | 100 | 6738 | 9.76 | 690.38 | 187.28 | 325.74 | 68.2 | 34.49 | 24 | 89 | 93 | 0.511 | 8056.5 | 12967.0 | true |
| B | sharegpt-zh | 1 | 100 | 6738 | 9.33 | 722.02 | 3.62 | 24.09 | 68.2 | 35.08 | 10 | 22 | 28 | 0.154 | 2178.5 | 8243.0 | true |
| B | sharegpt-zh | 2 | 100 | 6738 | 9.37 | 719.33 | 3.27 | 28.88 | 68.2 | 35.10 | 10 | 22 | 28 | 0.154 | 2178.5 | 8243.0 | true |
| broken | funes-memory | 1 | 240 | 38703 | 63.43 | 610.16 | 0.02 | 0.03 | 155.7 | 225.59 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | funes-memory | 2 | 240 | 38703 | 63.31 | 611.34 | 0.02 | 0.03 | 156.9 | 224.95 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | sharegpt-en | 1 | 100 | 6738 | 9.95 | 677.11 | 0.02 | 0.03 | 48.8 | 35.37 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | sharegpt-en | 2 | 100 | 6738 | 9.30 | 724.75 | 0.02 | 0.03 | 48.9 | 35.08 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | sharegpt-zh | 1 | 100 | 6738 | 9.54 | 706.01 | 0.02 | 0.03 | 47.0 | 34.62 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | sharegpt-zh | 2 | 100 | 6738 | 9.57 | 704.13 | 0.02 | 0.03 | 47.9 | 35.33 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | swe-chat-zh | 1 | 100 | 103760 | 211.59 | 490.37 | 0.02 | 0.03 | 326.5 | 563.13 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | swe-chat-zh | 2 | 100 | 103760 | 239.89 | 432.52 | 0.02 | 0.11 | 310.5 | 562.27 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | swe-chat-pt | 1 | 36 | 38476 | 77.69 | 495.24 | 0.03 | 0.15 | 144.4 | 221.57 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | swe-chat-pt | 2 | 36 | 38476 | 77.20 | 498.38 | 0.02 | 0.09 | 152.3 | 222.49 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | thomasmustier-pi-sessions | 1 | 100 | 161048 | 534.59 | 301.25 | 0.03 | 0.04 | 704.9 | 1148.09 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | thomasmustier-pi-sessions | 2 | 100 | 161048 | 614.80 | 261.95 | 0.03 | 0.12 | 745.8 | 1149.31 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |

## Blocked sets (B/C)

| set | systems | status | messages | reason | evidence |
| --- | --- | --- | ---: | --- | --- |
| funes-memory | B, C | blocked | 38,703 | Store.Search fails when a query matches >32766 memories (SQLite variable limit); recorded blocked for B/C in this audition (engine bug item 128); not a benchmark verdict | memory_service.go:802 collects every matched memory id with no LIMIT; :905/:926 builds one ? placeholder per id; modernc SQLite MAX_VARIABLE_NUMBER=32766; observed on funes-memory q011: 33,398 matches of 38,703 messages, error: sqlite: get sources for memories: SQL logic error: too many SQL variables (1) |
| swe-chat-zh | B, C | blocked | 103,760 | Store.Search fails when a query matches >32766 memories (SQLite variable limit); recorded blocked for B/C in this audition (engine bug item 128); not a benchmark verdict | memory_service.go:802 collects every matched memory id with no LIMIT; :905/:926 builds one ? placeholder per id; modernc SQLite MAX_VARIABLE_NUMBER=32766; observed on funes-memory q011: 33,398 matches of 38,703 messages, error: sqlite: get sources for memories: SQL logic error: too many SQL variables (1) |
| swe-chat-pt | B, C | blocked | 38,476 | Store.Search fails when a query matches >32766 memories (SQLite variable limit); recorded blocked for B/C in this audition (engine bug item 128); not a benchmark verdict | memory_service.go:802 collects every matched memory id with no LIMIT; :905/:926 builds one ? placeholder per id; modernc SQLite MAX_VARIABLE_NUMBER=32766; observed on funes-memory q011: 33,398 matches of 38,703 messages, error: sqlite: get sources for memories: SQL logic error: too many SQL variables (1) |
| thomasmustier-pi-sessions | B, C | blocked | 161,048 | Store.Search fails when a query matches >32766 memories (SQLite variable limit); recorded blocked for B/C in this audition (engine bug item 128); not a benchmark verdict | memory_service.go:802 collects every matched memory id with no LIMIT; :905/:926 builds one ? placeholder per id; modernc SQLite MAX_VARIABLE_NUMBER=32766; observed on funes-memory q011: 33,398 matches of 38,703 messages, error: sqlite: get sources for memories: SQL logic error: too many SQL variables (1) |

## Determinism and noise floor (hits/ranks only)

| system | set | repeats | hits/ranks identical | found@8 range | MRR range | hit@1 range | hit@5 range |
| --- | --- | ---: | :---: | ---: | ---: | ---: | ---: |
| B | sharegpt-en | 2 | true | 0 | 0.0000 | 0 | 0 |
| B | sharegpt-zh | 2 | true | 0 | 0.0000 | 0 | 0 |
| broken | funes-memory | 2 | true | 0 | 0.0000 | 0 | 0 |
| broken | sharegpt-en | 2 | true | 0 | 0.0000 | 0 | 0 |
| broken | sharegpt-zh | 2 | true | 0 | 0.0000 | 0 | 0 |
| broken | swe-chat-zh | 2 | true | 0 | 0.0000 | 0 | 0 |
| broken | swe-chat-pt | 2 | true | 0 | 0.0000 | 0 | 0 |
| broken | thomasmustier-pi-sessions | 2 | true | 0 | 0.0000 | 0 | 0 |

## Mapping

- Adapter: message-level primary (no exchange framing, no neighbors, no chunking)
- Record: one memory record per non-empty message of every listed session, in one shared bank
- Content: message text verbatim = baseline.py text_of(message) (reasoning_content, content, tool_calls name/arguments joined by newline)
- Metadata tags: `session_id`, `message`, `set`, `harness`
- Query: question verbatim once per question in the set language; no query-writer, no translation
- Limit: 8
- Hits mapping: record tags session_id + message index (1 record = 1 message = 1 hit; never parsed from text)
- `chars` formula: sum of utf8 character (rune) counts of the returned top-8 message texts (item content), no JSON wrappers; same definition as baseline.py's length of their text
- Latency: engine store.Search wall time per question (p50/p95 nearest-rank), tag metadata mapping excluded
- Surface: Go store API (sqlite.Store Search/Remember), not MCP
- Scratch DB: fresh temp SQLite DB per set/repeat; engine Open pragmas (WAL, foreign_keys, busy_timeout) plus max 1 connection and synchronous=OFF (scratch durability disabled; retrieval behavior unchanged)

## Notes

- Phase 1 covers published BM25 reproduction, system B (lexical-only) and the broken retrieval-off build; system C hybrid is probed separately and not run in Phase 1.
- Published BM25 reproduction re-scores the pinned published BM25 hits from huggingface/recall-eval-hits with the dataset's stdlib score.py and compares against the README table (hit@1/hit@5/found@8/MRR exact; reply p50 at the README's 0.1k precision).
- Latency is engine store.Search wall time per question (nearest-rank p50/p95), tag metadata mapping excluded; measurements ran on a shared host and are not latency-isolated.
- chars = sum of utf8 rune counts of the returned top-8 message texts (item content), no JSON wrappers; p50 matches score.py statistics.median, p95 is nearest-rank; tokens/query = chars/4.
- Broken build is a scratch copy with retrieval off (Search/SearchLexical return empty results); the patch is never committed and is recorded in docs/design/evals/auditions/recall-eval.md.
- Host load average at report time: 7.35 7.68 8.93 5/2054 319903.
- Blocked B/C sets (recorded, not executed for B/C; broken build still ran): funes-memory, swe-chat-zh, swe-chat-pt, thomasmustier-pi-sessions. Engine bug evidence is in blocked_sets; this is not a benchmark verdict.
