# OpenLore LoCoMo-Conv retrieval-only audition

- Generated (UTC): `2026-12-26T20:32:24Z`
- System: `main-hybrid` (lexical-only=false)
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `5eaaefeac795db287dda231b823e578d07db500ed5c6f323ff01dc2f94d55075`
- Model: `ibm-granite/granite-embedding-97m-multilingual-r2` retrieval_mode=`hybrid` (hybrid configured via 'bank set-embedding --db <tmp> --bank default --model ibm-granite/granite-embedding-97m-multilingual-r2' on fresh DB)
- Model artifact: ONNX `onnx/model.onnx` precision `fp32` sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70` (390004608 bytes), model disk 415321540 bytes, dims 384
- Dataset: `locomo10_dialog` (MiuLab/LoCoMo-Conv @ `1925e924c36e632283ea91f2212157829f4e0e45`) sha256 `d23f955e103d7cc670bda28795bfc8a08968010f7962d643d8c3380bd2511dbc`, 6928601 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json
- Composed clusters: `locomo10_multimem_full` sha256 `4e9f1771d7a916fa7f55fb56fc4aeae6e2f4afc196de22ff5170f147f3531e95`, 1983103 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json
- License: no LICENSE file in MiuLab/LoCoMo-Conv @ 1925e924; underlying conversations/QA from snap-research/locomo under CC BY-NC 4.0; cite both papers; dataset never committed
- Tokenizer: `Qwen/Qwen3-0.6B` revision `c1899de289a04d12100db370d81485cdf75e47ca` sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4` (exact, special_tokens=false, separator=newline)
- Retrieval: `memory_search` `limit=100`, ranking top-K=10
- Cost: USD 0 (retrieval-only; local embeddings; no LLM answerer or judge)
- Counts: conversations=10, sessions=272, turns_ingested=5882, queries_total=6581, queries_scored=6569, queries_excluded=12, unresolved_tokens=30, unresolved_questions=30, supportive_memory_entries=11878
- Repeats: 2; total runtime 16349.27 s; host linux/amd64

## Summary across repeats (mean / spread)

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.1839/0.0000 | 0.3056/0.0000 | 0.4477/0.0000 | 0.3281/0.0000 | 0.3288/0.0000 | 30.60/0.00 | 38.26/0.00 | 52.23/0.00 | 495.2/567.2 | 1831.2/2525.4 |
| style dialog | 1982 | 0.2605/0.0000 | 0.4199/0.0000 | 0.5776/0.0000 | 0.3938/0.0000 | 0.4237/0.0000 | 45.31/0.00 | 54.19/0.00 | 68.82/0.00 | 343.8/373.2 | 1311.0/2001.4 |
| style implicit | 1982 | 0.0801/0.0000 | 0.1524/0.0000 | 0.2807/0.0000 | 0.1525/0.0000 | 0.1745/0.0000 | 18.06/0.00 | 26.03/0.00 | 40.62/0.00 | 460.5/513.5 | 1551.2/2247.9 |
| style counterfactual | 1536 | 0.2982/0.0000 | 0.4678/0.0000 | 0.6129/0.0000 | 0.4514/0.0000 | 0.4699/0.0000 | 47.20/0.00 | 55.73/0.00 | 69.92/0.00 | 555.2/547.7 | 1846.8/2566.5 |
| style composed | 1069 | 0.0698/0.0000 | 0.1444/0.0000 | 0.2793/0.0000 | 0.3548/0.0000 | 0.2363/0.0000 | 2.71/0.00 | 6.27/0.00 | 17.59/0.00 | 898.6/1004.5 | 2561.0/3427.2 |

## Repeat 1

- Resources: peak RSS 1414.28 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 5511.33 s (1.07 turns/s), disk peak conversation 7684512 bytes, disk sum conversations 72387280 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 12955.95 s

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.1839 | 0.3056 | 0.4477 | 0.3281 | 0.3288 | 30.60 | 38.26 | 52.23 | 778.8 | 3093.8 |
| dialog | 1982 | 0.2605 | 0.4199 | 0.5776 | 0.3938 | 0.4237 | 45.31 | 54.19 | 68.82 | 530.4 | 2311.7 |
| implicit | 1982 | 0.0801 | 0.1524 | 0.2807 | 0.1525 | 0.1745 | 18.06 | 26.03 | 40.62 | 717.3 | 2675.2 |
| counterfactual | 1536 | 0.2982 | 0.4678 | 0.6129 | 0.4514 | 0.4699 | 47.20 | 55.73 | 69.92 | 829.0 | 3130.1 |
| composed | 1069 | 0.0698 | 0.1444 | 0.2793 | 0.3548 | 0.2363 | 2.71 | 6.27 | 17.59 | 1400.8 | 4274.6 |

## Repeat 2

- Resources: peak RSS 1691.84 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 1565.26 s (3.76 turns/s), disk peak conversation 7750240 bytes, disk sum conversations 72461872 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 3393.32 s

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.1839 | 0.3056 | 0.4477 | 0.3281 | 0.3288 | 30.60 | 38.26 | 52.23 | 211.6 | 568.5 |
| dialog | 1982 | 0.2605 | 0.4199 | 0.5776 | 0.3938 | 0.4237 | 45.31 | 54.19 | 68.82 | 157.2 | 310.4 |
| implicit | 1982 | 0.0801 | 0.1524 | 0.2807 | 0.1525 | 0.1745 | 18.06 | 26.03 | 40.62 | 203.8 | 427.3 |
| counterfactual | 1536 | 0.2982 | 0.4678 | 0.6129 | 0.4514 | 0.4699 | 47.20 | 55.73 | 69.92 | 281.3 | 563.6 |
| composed | 1069 | 0.0698 | 0.1444 | 0.2793 | 0.3548 | 0.2363 | 2.71 | 6.27 | 17.59 | 396.4 | 847.3 |

## By conversation (last repeat)

| Sample | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 617 | 0.2189 | 0.3358 | 0.4970 | 0.3351 | 0.3572 |
| conv-30 | 327 | 0.1870 | 0.3136 | 0.4696 | 0.3092 | 0.3322 |
| conv-41 | 623 | 0.2169 | 0.3310 | 0.4978 | 0.3523 | 0.3645 |
| conv-42 | 863 | 0.1825 | 0.2906 | 0.4060 | 0.3194 | 0.3100 |
| conv-43 | 788 | 0.1827 | 0.3269 | 0.4822 | 0.3472 | 0.3462 |
| conv-44 | 534 | 0.1528 | 0.2653 | 0.4089 | 0.2832 | 0.2891 |
| conv-47 | 616 | 0.1736 | 0.3006 | 0.4323 | 0.3088 | 0.3143 |
| conv-48 | 809 | 0.1918 | 0.3174 | 0.4569 | 0.3435 | 0.3393 |
| conv-49 | 746 | 0.1625 | 0.2747 | 0.3929 | 0.3467 | 0.3142 |
| conv-50 | 646 | 0.1707 | 0.3010 | 0.4533 | 0.3107 | 0.3201 |

## Unresolved evidence (last repeat)

30 unresolved tokens; see JSON report for full rows.

## Notes

- Retrieval-only benchmark: no LLM answerer or judge; cost is $0.
- Ranking uses top-10 returned turn identities mapped only through `memory_read` `tags.turn_id`, with LoCoMo v1-compatible evidence canonicalization (`locomo.ResolveEvidence`).
- Complete-evidence five/short/long uses the same rule and Qwen3-0.6B tokenizer cutoffs as the LoCoMo v2 anchor.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- LoCoMo-Conv is a retrieval-only adaptation; dialog, implicit, counterfactual and composed styles are reported separately because counterfactual/composed queries can test reasoning beyond retrieval.
