# recall-eval addendum report

- Generated: `2026-12-27T01:11:18Z`
- Branch: `erickdevup/recall-eval-addendum`
- Base commit: `fda49b8457646dcc23f746f38ee811bee1cce183`
- Engine commit: `df19c95b5e9d9de572d0cd1c730b966db012e160`
- Harness binary SHA-256: `b31680ffadb7dfb08d0e8f287aca16279fd30160d855c3ce12accb75dc07e412`
- Broken binary SHA-256: `cd89c0a6fa92bb0b0ae54ec88c24924d30c6d62f753904d06a71fb40c2cbc746`
- Broken build base commit: `fda49b8457646dcc23f746f38ee811bee1cce183`
- Broken patch: temporary retrieval-off patch in internal/infra/sqlite/memory_service.go (Search and SearchLexical return empty results), scratch copy of base fda49b8 (includes item 128 fix); never committed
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
| swe-chat-zh | 100 | 11 | 52 | 67 | 0.299 | 4,314 | 11/52/67/0.299/4.3k | true |
| swe-chat-pt | 36 | 10 | 23 | 28 | 0.444 | 20,900 | 10/23/28/0.444/20.9k | true |
| thomasmustier-pi-sessions | 100 | 27 | 51 | 58 | 0.369 | 17,254 | 27/51/58/0.369/17.3k | true |

## System runs

| system | set | repeat | questions | messages | ingest s | ingest msg/s | query s | runtime s | search p50 ms | search p95 ms | peak RSS MiB | DB MiB | hit@1 | hit@5 | found@8 | MRR | reply p50 chars | reply p95 chars | score.py ok |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | :---: |
| B | funes-memory | 1 | 240 | 38703 | 57.28 | 675.65 | 210.95 | 268.25 | 857.38 | 1192.11 | 347.7 | 225.06 | 34 | 91 | 111 | 0.235 | 20292.5 | 134324.0 | true |
| B | funes-memory | 2 | 240 | 38703 | 58.31 | 663.76 | 233.08 | 291.41 | 840.53 | 1238.03 | 347.7 | 225.00 | 34 | 91 | 111 | 0.235 | 20292.5 | 134324.0 | true |
| B | swe-chat-zh | 1 | 100 | 103760 | 149.44 | 694.33 | 109.00 | 258.47 | 598.84 | 3225.60 | 635.6 | 561.82 | 4 | 20 | 25 | 0.104 | 9106.0 | 47136.0 | true |
| B | swe-chat-zh | 2 | 100 | 103760 | 162.94 | 636.79 | 84.89 | 247.87 | 475.50 | 3093.64 | 635.6 | 561.22 | 4 | 20 | 25 | 0.104 | 9106.0 | 47136.0 | true |
| B | swe-chat-pt | 1 | 36 | 38476 | 56.09 | 686.03 | 16.91 | 73.01 | 441.78 | 661.98 | 635.6 | 222.05 | 9 | 23 | 26 | 0.436 | 19629.0 | 44568.0 | true |
| B | swe-chat-pt | 2 | 36 | 38476 | 58.80 | 654.32 | 47.47 | 106.31 | 667.27 | 5152.33 | 635.6 | 221.86 | 9 | 23 | 26 | 0.436 | 19629.0 | 44568.0 | true |
| B | thomasmustier-pi-sessions | 1 | 100 | 161048 | 389.63 | 413.33 | 252.07 | 641.72 | 2270.00 | 3236.95 | 1778.9 | 1150.71 | 27 | 50 | 56 | 0.361 | 18319.5 | 91846.0 | true |
| B | thomasmustier-pi-sessions | 2 | 100 | 161048 | 246.25 | 654.00 | 332.94 | 579.21 | 3174.76 | 4579.32 | 1815.8 | 1148.79 | 27 | 50 | 56 | 0.361 | 18319.5 | 91846.0 | true |
| broken | funes-memory | 1 | 240 | 38703 | 58.35 | 663.31 | 0.00 | 58.38 | 0.01 | 0.02 | 152.2 | 225.00 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | funes-memory | 2 | 240 | 38703 | 53.49 | 723.60 | 0.01 | 53.50 | 0.02 | 0.04 | 152.3 | 224.49 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | swe-chat-zh | 1 | 100 | 103760 | 133.59 | 776.68 | 0.00 | 133.61 | 0.01 | 0.02 | 327.6 | 562.09 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | swe-chat-zh | 2 | 100 | 103760 | 108.64 | 955.04 | 0.00 | 108.66 | 0.02 | 0.03 | 329.4 | 562.60 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | swe-chat-pt | 1 | 36 | 38476 | 43.11 | 892.52 | 0.00 | 43.12 | 0.02 | 0.03 | 153.1 | 222.16 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | swe-chat-pt | 2 | 36 | 38476 | 45.30 | 849.41 | 0.00 | 45.31 | 0.01 | 0.02 | 150.8 | 222.07 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | thomasmustier-pi-sessions | 1 | 100 | 161048 | 209.69 | 768.03 | 0.00 | 209.70 | 0.01 | 0.02 | 755.4 | 1148.92 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |
| broken | thomasmustier-pi-sessions | 2 | 100 | 161048 | 192.70 | 835.73 | 0.00 | 192.72 | 0.02 | 0.03 | 758.3 | 1149.53 | 0 | 0 | 0 | 0.000 | 0.0 | 0.0 | true |

## Reply chars and tokens per query (chars/4)

| system | set | repeat | chars mean | chars p50 | chars p95 | tokens/query mean | tokens/query p50 | tokens/query p95 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| B | funes-memory | 1 | 37169.31 | 20292.50 | 134324.00 | 9292.33 | 5073.12 | 33581.00 |
| B | funes-memory | 2 | 37169.31 | 20292.50 | 134324.00 | 9292.33 | 5073.12 | 33581.00 |
| B | swe-chat-zh | 1 | 14066.60 | 9106.00 | 47136.00 | 3516.65 | 2276.50 | 11784.00 |
| B | swe-chat-zh | 2 | 14066.60 | 9106.00 | 47136.00 | 3516.65 | 2276.50 | 11784.00 |
| B | swe-chat-pt | 1 | 20120.11 | 19629.00 | 44568.00 | 5030.03 | 4907.25 | 11142.00 |
| B | swe-chat-pt | 2 | 20120.11 | 19629.00 | 44568.00 | 5030.03 | 4907.25 | 11142.00 |
| B | thomasmustier-pi-sessions | 1 | 29357.22 | 18319.50 | 91846.00 | 7339.31 | 4579.88 | 22961.50 |
| B | thomasmustier-pi-sessions | 2 | 29357.22 | 18319.50 | 91846.00 | 7339.31 | 4579.88 | 22961.50 |
| broken | funes-memory | 1 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| broken | funes-memory | 2 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| broken | swe-chat-zh | 1 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| broken | swe-chat-zh | 2 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| broken | swe-chat-pt | 1 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| broken | swe-chat-pt | 2 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| broken | thomasmustier-pi-sessions | 1 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| broken | thomasmustier-pi-sessions | 2 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |

## Determinism and noise floor (hits/ranks only)

| system | set | repeats | hits/ranks identical | found@8 range | MRR range | hit@1 range | hit@5 range |
| --- | --- | ---: | :---: | ---: | ---: | ---: | ---: |
| B | funes-memory | 2 | true | 0 | 0.0000 | 0 | 0 |
| B | swe-chat-zh | 2 | true | 0 | 0.0000 | 0 | 0 |
| B | swe-chat-pt | 2 | true | 0 | 0.0000 | 0 | 0 |
| B | thomasmustier-pi-sessions | 2 | true | 0 | 0.0000 | 0 | 0 |
| broken | funes-memory | 2 | true | 0 | 0.0000 | 0 | 0 |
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

- Addendum covers published BM25 reproduction, system B (lexical-only) and the broken retrieval-off control on the four sets previously blocked by Store.Search SQLite variable limit (engine bug item 128); system C is not run.
- Published BM25 reproduction re-scores the pinned published BM25 hits from huggingface/recall-eval-hits with the dataset's stdlib score.py and compares against the README table (hit@1/hit@5/found@8/MRR exact; reply p50 at the README's 0.1k precision).
- Latency is engine store.Search wall time per question (nearest-rank p50/p95), tag metadata mapping excluded; measurements ran on a shared host and are not latency-isolated.
- chars = sum of utf8 rune counts of the returned top-8 message texts (item content), no JSON wrappers; p50 matches score.py statistics.median, p95 is nearest-rank; tokens/query = chars/4.
- Broken build is a scratch copy with retrieval off (Search/SearchLexical return empty results); the patch is never committed and is recorded in docs/design/evals/auditions/recall-eval.md.
- Host load average at report time: 4.08 4.26 5.00 2/1569 517154.
- Local baseline.py BM25 reproduction was not requested (--baseline-python empty); published-hits re-scoring is the recorded reproduction.
- Addendum requested after engine bug item 128 (Store.Search SQLite variable limit) was fixed in main 8a592e4; runs use main base fda49b8457646dcc23f746f38ee811bee1cce183 (includes the fix), with the same pins, pre-registered rule, message-level mapping, limit=8 and chars formula as Phase 1.
- The four sets previously recorded blocked for B/C in Phase 1 are run here with system B (lexical-only) and the broken retrieval-off paired control (2 repeats each); existing Phase 1 and probe reports are untouched/immutable.
- Pre-registered decision rule unchanged by this addendum; verdict remains gate-only (no canonical row); system C is not run (budget cap/throughput unchanged; isolated probe projection 326.26 min/repeat on sharegpt-en vs 45 min cap).
