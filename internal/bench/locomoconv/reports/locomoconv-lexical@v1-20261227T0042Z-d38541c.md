# OpenLore LoCoMo-Conv retrieval-only audition

- Generated (UTC): `2026-12-27T00:48:01Z`
- Run id: `locomoconv-lexical@v1-20261227T0042Z-d38541c`
- System: `lexical-only` (lexical-only=true)
- Legend: protocol=`retrieval-only (adapted)`; embedder=`none (lexical-only; no embedding model loaded)`; tokens/query: Tokens returned per query estimated as chars/4 (ceil(total returned runes / 4)) over the contents of the top-10 returned memory_search results; reported mean / p50 / p95.; shared bank: one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank
- Gates: leaks=n/a (no cross-bank leak scenario: each conversation runs in an isolated fresh temp SQLite DB with one bank; leaks=0 is not measured by a cross-bank test); abstention=n/a (LoCoMo-Conv queries all expect gold evidence; there are no unanswerable/abstention cases (empty-evidence rows are excluded queries, not abstention tests)); as_of=n/a (no as_of/time-filter query in LoCoMo-Conv; the adapter never passes as_of); lineage=n/a (no derived or superseded memories are created; only kind=turn turns are remembered, so there is no lineage/supersession expectation)
- Retrieval note: lexical-only mode: no embedding model loaded; each fresh conversation bank cleared with 'openlore bank set-embedding --db <tmp> --bank default --clear' before ingest/search
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `a783a5a2d3c883cbe03ecae4f8f3bcf824107d94b371220206d13b33342ed11f`
- Model: `none (embedding disabled)` retrieval_mode=`lexical-only` (lexical-only via 'openlore bank set-embedding --db <tmp> --bank default --clear' on fresh DB)
- Dataset: `locomo10_dialog` (MiuLab/LoCoMo-Conv @ `1925e924c36e632283ea91f2212157829f4e0e45`) sha256 `d23f955e103d7cc670bda28795bfc8a08968010f7962d643d8c3380bd2511dbc`, 6928601 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json
- Composed clusters: `locomo10_multimem_full` sha256 `4e9f1771d7a916fa7f55fb56fc4aeae6e2f4afc196de22ff5170f147f3531e95`, 1983103 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json
- License: no LICENSE file in MiuLab/LoCoMo-Conv @ 1925e924 (owner should confirm use of this unlicensed derivative); underlying conversations/QA from snap-research/locomo (Maharana et al., 2024, LoCoMo) under CC BY-NC 4.0 https://creativecommons.org/licenses/by-nc/4.0/; cite both papers; dataset never committed
- Tokenizer: `Qwen/Qwen3-0.6B` revision `c1899de289a04d12100db370d81485cdf75e47ca` sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4` (exact, special_tokens=false, separator=newline)
- Retrieval: `memory_search` `limit=100`, ranking top-K=10
- Cost: USD 0 (retrieval-only; local embeddings; no LLM answerer or judge)
- Counts: conversations=10, sessions=272, turns_ingested=5882, queries_total=6581, queries_scored=6569, queries_excluded=12, unresolved_tokens=30, unresolved_questions=30, supportive_memory_entries=11878
- Repeats: 2; total runtime 336.16 s; host linux/amd64

## Summary across repeats (mean / spread)

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.1437/0.0000 | 0.2227/0.0000 | 0.3291/0.0000 | 0.2410/0.0000 | 0.2413/0.0000 | 22.64/0.00 | 28.16/0.00 | 38.10/0.00 | 17.5/1.5 | 46.6/1.0 |
| style dialog | 1982 | 0.2301/0.0000 | 0.3439/0.0000 | 0.4666/0.0000 | 0.3293/0.0000 | 0.3497/0.0000 | 36.88/0.00 | 44.40/0.00 | 56.05/0.00 | 12.5/1.6 | 26.9/4.0 |
| style implicit | 1982 | 0.0362/0.0000 | 0.0759/0.0000 | 0.1603/0.0000 | 0.0789/0.0000 | 0.0925/0.0000 | 9.03/0.00 | 13.93/0.00 | 24.52/0.00 | 17.4/1.9 | 35.7/2.4 |
| style counterfactual | 1536 | 0.2438/0.0000 | 0.3526/0.0000 | 0.4896/0.0000 | 0.3533/0.0000 | 0.3686/0.0000 | 36.85/0.00 | 44.01/0.00 | 54.75/0.00 | 19.6/1.1 | 39.8/3.0 |
| style composed | 1069 | 0.0388/0.0000 | 0.0838/0.0000 | 0.1565/0.0000 | 0.2164/0.0000 | 0.1336/0.0000 | 1.03/0.00 | 1.68/0.00 | 6.08/0.00 | 31.6/1.2 | 67.1/0.3 |

## Tokens returned per query (top-10 content, chars/4)

| Scope | Questions | Mean mean/spread | p50 mean/spread | p95 mean/spread |
| --- | --- | --- | --- | --- |
| Overall | 6569 | 404.1/0.0 | 402.0/0.0 | 539.0/0.0 |
| style dialog | 1982 | 362.1/0.0 | 363.0/0.0 | 487.0/0.0 |
| style implicit | 1982 | 401.7/0.0 | 398.0/0.0 | 525.0/0.0 |
| style counterfactual | 1536 | 431.4/0.0 | 429.0/0.0 | 558.0/0.0 |
| style composed | 1069 | 447.1/0.0 | 443.0/0.0 | 576.0/0.0 |

## Repeat 1

- Resources: peak RSS 37.62 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 25.06 s (234.67 turns/s), disk peak conversation 6357984 bytes, disk sum conversations 60071040 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 181.28 s
- Tokens returned per query (top-10 content, chars/4): mean 404.1, p50 402.0, p95 539.0

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.1437 | 0.2227 | 0.3291 | 0.2410 | 0.2413 | 22.64 | 28.16 | 38.10 | 18.3 | 47.1 |
| dialog | 1982 | 0.2301 | 0.3439 | 0.4666 | 0.3293 | 0.3497 | 36.88 | 44.40 | 56.05 | 13.4 | 28.9 |
| implicit | 1982 | 0.0362 | 0.0759 | 0.1603 | 0.0789 | 0.0925 | 9.03 | 13.93 | 24.52 | 18.3 | 36.9 |
| counterfactual | 1536 | 0.2438 | 0.3526 | 0.4896 | 0.3533 | 0.3686 | 36.85 | 44.01 | 54.75 | 20.2 | 41.4 |
| composed | 1069 | 0.0388 | 0.0838 | 0.1565 | 0.2164 | 0.1336 | 1.03 | 1.68 | 6.08 | 32.2 | 67.2 |

## Repeat 2

- Resources: peak RSS 37.39 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 12.08 s (486.75 turns/s), disk peak conversation 6300280 bytes, disk sum conversations 59976256 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 154.88 s
- Tokens returned per query (top-10 content, chars/4): mean 404.1, p50 402.0, p95 539.0

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.1437 | 0.2227 | 0.3291 | 0.2410 | 0.2413 | 22.64 | 28.16 | 38.10 | 16.8 | 46.1 |
| dialog | 1982 | 0.2301 | 0.3439 | 0.4666 | 0.3293 | 0.3497 | 36.88 | 44.40 | 56.05 | 11.7 | 24.9 |
| implicit | 1982 | 0.0362 | 0.0759 | 0.1603 | 0.0789 | 0.0925 | 9.03 | 13.93 | 24.52 | 16.4 | 34.5 |
| counterfactual | 1536 | 0.2438 | 0.3526 | 0.4896 | 0.3533 | 0.3686 | 36.85 | 44.01 | 54.75 | 19.1 | 38.3 |
| composed | 1069 | 0.0388 | 0.0838 | 0.1565 | 0.2164 | 0.1336 | 1.03 | 1.68 | 6.08 | 31.0 | 66.9 |

## By conversation (last repeat)

| Sample | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 617 | 0.1624 | 0.2427 | 0.3623 | 0.2375 | 0.2578 |
| conv-30 | 327 | 0.1594 | 0.2349 | 0.3490 | 0.2367 | 0.2530 |
| conv-41 | 623 | 0.1582 | 0.2429 | 0.3215 | 0.2410 | 0.2456 |
| conv-42 | 863 | 0.1483 | 0.2306 | 0.3196 | 0.2442 | 0.2409 |
| conv-43 | 788 | 0.1417 | 0.2297 | 0.3421 | 0.2499 | 0.2474 |
| conv-44 | 534 | 0.1124 | 0.1854 | 0.2900 | 0.2017 | 0.2046 |
| conv-47 | 616 | 0.1265 | 0.2066 | 0.3003 | 0.2114 | 0.2173 |
| conv-48 | 809 | 0.1621 | 0.2327 | 0.3490 | 0.2682 | 0.2617 |
| conv-49 | 746 | 0.1184 | 0.1898 | 0.3133 | 0.2555 | 0.2307 |
| conv-50 | 646 | 0.1484 | 0.2309 | 0.3445 | 0.2412 | 0.2490 |

## Unresolved evidence (last repeat)

30 unresolved tokens; see JSON report for full rows.

## Notes

- Legend: protocol=`retrieval-only (adapted)`; embedder=`none (lexical-only; no embedding model loaded)`; tokens/query: Tokens returned per query estimated as chars/4 (ceil(total returned runes / 4)) over the contents of the top-10 returned memory_search results; reported mean / p50 / p95.; shared bank: one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank
- Gates: leaks=n/a (no cross-bank leak scenario: each conversation runs in an isolated fresh temp SQLite DB with one bank; leaks=0 is not measured by a cross-bank test); abstention=n/a (LoCoMo-Conv queries all expect gold evidence; there are no unanswerable/abstention cases (empty-evidence rows are excluded queries, not abstention tests)); as_of=n/a (no as_of/time-filter query in LoCoMo-Conv; the adapter never passes as_of); lineage=n/a (no derived or superseded memories are created; only kind=turn turns are remembered, so there is no lineage/supersession expectation)
- Retrieval-only benchmark: no LLM answerer or judge; cost is $0.
- Ranking uses top-10 returned turn identities mapped only through `memory_read` `tags.turn_id`, with LoCoMo v1-compatible evidence canonicalization (`locomo.ResolveEvidence`).
- Complete-evidence five/short/long uses the same rule and Qwen3-0.6B tokenizer cutoffs as the LoCoMo v2 anchor.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- LoCoMo-Conv is a retrieval-only adaptation; dialog, implicit, counterfactual and composed styles are reported separately because counterfactual/composed queries can test reasoning beyond retrieval.
