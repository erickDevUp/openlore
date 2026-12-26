# OpenLore LoCoMo-Conv retrieval-only audition

- Generated (UTC): `2026-12-26T17:18:44Z`
- System: `lexical-only` (lexical-only=true)
- Retrieval note: preliminary lexical-only mode: no embedding model loaded; each fresh conversation bank cleared with 'openlore bank set-embedding --db <tmp> --bank default --clear' before ingest/search
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `5eaaefeac795db287dda231b823e578d07db500ed5c6f323ff01dc2f94d55075`
- Model: `none (embedding disabled)` retrieval_mode=`lexical-only` (lexical-only via 'openlore bank set-embedding --db <tmp> --bank default --clear' on fresh DB)
- Dataset: `locomo10_dialog` (MiuLab/LoCoMo-Conv @ `1925e924c36e632283ea91f2212157829f4e0e45`) sha256 `d23f955e103d7cc670bda28795bfc8a08968010f7962d643d8c3380bd2511dbc`, 6928601 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json
- Composed clusters: `locomo10_multimem_full` sha256 `4e9f1771d7a916fa7f55fb56fc4aeae6e2f4afc196de22ff5170f147f3531e95`, 1983103 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json
- License: no LICENSE file in MiuLab/LoCoMo-Conv @ 1925e924; underlying conversations/QA from snap-research/locomo under CC BY-NC 4.0; cite both papers; dataset never committed
- Tokenizer: `Qwen/Qwen3-0.6B` revision `c1899de289a04d12100db370d81485cdf75e47ca` sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4` (exact, special_tokens=false, separator=newline)
- Retrieval: `memory_search` `limit=100`, ranking top-K=10
- Cost: USD 0 (retrieval-only; local embeddings; no LLM answerer or judge)
- Counts: conversations=10, sessions=272, turns_ingested=5882, queries_total=6581, queries_scored=6569, queries_excluded=12, unresolved_tokens=30, unresolved_questions=30, supportive_memory_entries=11878
- Repeats: 2; total runtime 764.05 s; host linux/amd64

## Summary across repeats (mean / spread)

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.1437/0.0000 | 0.2227/0.0000 | 0.3291/0.0000 | 0.2410/0.0000 | 0.2413/0.0000 | 22.64/0.00 | 28.16/0.00 | 38.10/0.00 | 39.3/18.3 | 102.9/35.7 |
| style dialog | 1982 | 0.2301/0.0000 | 0.3439/0.0000 | 0.4666/0.0000 | 0.3293/0.0000 | 0.3497/0.0000 | 36.88/0.00 | 44.40/0.00 | 56.05/0.00 | 28.4/14.5 | 63.4/21.4 |
| style implicit | 1982 | 0.0362/0.0000 | 0.0759/0.0000 | 0.1603/0.0000 | 0.0789/0.0000 | 0.0925/0.0000 | 9.03/0.00 | 13.93/0.00 | 24.52/0.00 | 38.9/20.4 | 83.3/33.0 |
| style counterfactual | 1536 | 0.2438/0.0000 | 0.3526/0.0000 | 0.4896/0.0000 | 0.3533/0.0000 | 0.3686/0.0000 | 36.85/0.00 | 44.01/0.00 | 54.75/0.00 | 42.9/21.2 | 91.3/33.5 |
| style composed | 1069 | 0.0388/0.0000 | 0.0838/0.0000 | 0.1565/0.0000 | 0.2164/0.0000 | 0.1336/0.0000 | 1.03/0.00 | 1.68/0.00 | 6.08/0.00 | 67.3/23.9 | 166.0/54.9 |

## Repeat 1

- Resources: peak RSS 36.38 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 52.62 s (111.78 turns/s), disk peak conversation 6275584 bytes, disk sum conversations 60079208 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 317.59 s

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.1437 | 0.2227 | 0.3291 | 0.2410 | 0.2413 | 22.64 | 28.16 | 38.10 | 30.1 | 85.0 |
| dialog | 1982 | 0.2301 | 0.3439 | 0.4666 | 0.3293 | 0.3497 | 36.88 | 44.40 | 56.05 | 21.2 | 52.7 |
| implicit | 1982 | 0.0362 | 0.0759 | 0.1603 | 0.0789 | 0.0925 | 9.03 | 13.93 | 24.52 | 28.7 | 66.8 |
| counterfactual | 1536 | 0.2438 | 0.3526 | 0.4896 | 0.3533 | 0.3686 | 36.85 | 44.01 | 54.75 | 32.3 | 74.5 |
| composed | 1069 | 0.0388 | 0.0838 | 0.1565 | 0.2164 | 0.1336 | 1.03 | 1.68 | 6.08 | 55.3 | 138.5 |

## Repeat 2

- Resources: peak RSS 36.52 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 52.90 s (111.19 turns/s), disk peak conversation 6271392 bytes, disk sum conversations 59992256 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 446.46 s

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.1437 | 0.2227 | 0.3291 | 0.2410 | 0.2413 | 22.64 | 28.16 | 38.10 | 48.4 | 120.7 |
| dialog | 1982 | 0.2301 | 0.3439 | 0.4666 | 0.3293 | 0.3497 | 36.88 | 44.40 | 56.05 | 35.7 | 74.1 |
| implicit | 1982 | 0.0362 | 0.0759 | 0.1603 | 0.0789 | 0.0925 | 9.03 | 13.93 | 24.52 | 49.1 | 99.8 |
| counterfactual | 1536 | 0.2438 | 0.3526 | 0.4896 | 0.3533 | 0.3686 | 36.85 | 44.01 | 54.75 | 53.5 | 108.1 |
| composed | 1069 | 0.0388 | 0.0838 | 0.1565 | 0.2164 | 0.1336 | 1.03 | 1.68 | 6.08 | 79.2 | 193.4 |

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

- Retrieval-only benchmark: no LLM answerer or judge; cost is $0.
- Ranking uses top-10 returned turn identities mapped only through `memory_read` `tags.turn_id`, with LoCoMo v1-compatible evidence canonicalization (`locomo.ResolveEvidence`).
- Complete-evidence five/short/long uses the same rule and Qwen3-0.6B tokenizer cutoffs as the LoCoMo v2 anchor.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- LoCoMo-Conv is a retrieval-only adaptation; dialog, implicit, counterfactual and composed styles are reported separately because counterfactual/composed queries can test reasoning beyond retrieval.
