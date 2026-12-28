# OpenLore LoCoMo-Conv retrieval-only audition

- Generated (UTC): `2026-12-27T03:07:24Z`
- Run id: `locomoconv-main@v1-20261227T0048Z-d38541c`
- System: `main-hybrid` (lexical-only=false)
- Legend: protocol=`retrieval-only (adapted)`; embedder=`ibm-granite/granite-embedding-97m-multilingual-r2 fp32 onnx/model.onnx (hybrid FTS5+RRF)`; tokens/query: Tokens returned per query estimated as chars/4 (ceil(total returned runes / 4)) over the contents of the top-10 returned memory_search results; reported mean / p50 / p95.; shared bank: one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank
- Gates: leaks=n/a (no cross-bank leak scenario: each conversation runs in an isolated fresh temp SQLite DB with one bank; leaks=0 is not measured by a cross-bank test); abstention=n/a (LoCoMo-Conv queries all expect gold evidence; there are no unanswerable/abstention cases (empty-evidence rows are excluded queries, not abstention tests)); as_of=n/a (no as_of/time-filter query in LoCoMo-Conv; the adapter never passes as_of); lineage=n/a (no derived or superseded memories are created; only kind=turn turns are remembered, so there is no lineage/supersession expectation)
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `a783a5a2d3c883cbe03ecae4f8f3bcf824107d94b371220206d13b33342ed11f`
- Model: `ibm-granite/granite-embedding-97m-multilingual-r2` retrieval_mode=`hybrid` (hybrid configured via 'bank set-embedding --db <tmp> --bank default --model ibm-granite/granite-embedding-97m-multilingual-r2' on fresh DB)
- Model artifact: ONNX `onnx/model.onnx` precision `fp32` sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70` (390004608 bytes), model disk 415321540 bytes, dims 384
- Dataset: `locomo10_dialog` (MiuLab/LoCoMo-Conv @ `1925e924c36e632283ea91f2212157829f4e0e45`) sha256 `d23f955e103d7cc670bda28795bfc8a08968010f7962d643d8c3380bd2511dbc`, 6928601 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json
- Composed clusters: `locomo10_multimem_full` sha256 `4e9f1771d7a916fa7f55fb56fc4aeae6e2f4afc196de22ff5170f147f3531e95`, 1983103 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json
- License: no LICENSE file in MiuLab/LoCoMo-Conv @ 1925e924 (owner should confirm use of this unlicensed derivative); underlying conversations/QA from snap-research/locomo (Maharana et al., 2024, LoCoMo) under CC BY-NC 4.0 https://creativecommons.org/licenses/by-nc/4.0/; cite both papers; dataset never committed
- Tokenizer: `Qwen/Qwen3-0.6B` revision `c1899de289a04d12100db370d81485cdf75e47ca` sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4` (exact, special_tokens=false, separator=newline)
- Retrieval: `memory_search` `limit=100`, ranking top-K=10
- Cost: USD 0 (retrieval-only; local embeddings; no LLM answerer or judge)
- Counts: conversations=10, sessions=272, turns_ingested=5882, queries_total=6581, queries_scored=6569, queries_excluded=12, unresolved_tokens=30, unresolved_questions=30, supportive_memory_entries=11878
- Repeats: 2; total runtime 8346.81 s; host linux/amd64

## Summary across repeats (mean / spread)

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.1839/0.0000 | 0.3056/0.0000 | 0.4477/0.0000 | 0.3281/0.0000 | 0.3288/0.0000 | 30.60/0.00 | 38.26/0.00 | 52.23/0.00 | 291.9/150.6 | 722.6/336.9 |
| style dialog | 1982 | 0.2605/0.0000 | 0.4199/0.0000 | 0.5776/0.0000 | 0.3938/0.0000 | 0.4237/0.0000 | 45.31/0.00 | 54.19/0.00 | 68.82/0.00 | 202.3/87.1 | 380.3/217.9 |
| style implicit | 1982 | 0.0801/0.0000 | 0.1524/0.0000 | 0.2807/0.0000 | 0.1525/0.0000 | 0.1745/0.0000 | 18.06/0.00 | 26.03/0.00 | 40.62/0.00 | 286.1/150.7 | 524.0/296.9 |
| style counterfactual | 1536 | 0.2982/0.0000 | 0.4678/0.0000 | 0.6129/0.0000 | 0.4514/0.0000 | 0.4699/0.0000 | 47.20/0.00 | 55.73/0.00 | 69.92/0.00 | 356.8/146.9 | 613.0/336.5 |
| style composed | 1069 | 0.0698/0.0000 | 0.1444/0.0000 | 0.2793/0.0000 | 0.3548/0.0000 | 0.2363/0.0000 | 2.71/0.00 | 6.27/0.00 | 17.59/0.00 | 507.7/223.6 | 1040.2/661.7 |

## Tokens returned per query (top-10 content, chars/4)

| Scope | Questions | Mean mean/spread | p50 mean/spread | p95 mean/spread |
| --- | --- | --- | --- | --- |
| Overall | 6569 | 399.0/0.0 | 396.0/0.0 | 542.0/0.0 |
| style dialog | 1982 | 375.3/0.0 | 376.0/0.0 | 506.0/0.0 |
| style implicit | 1982 | 389.0/0.0 | 386.0/0.0 | 524.0/0.0 |
| style counterfactual | 1536 | 417.3/0.0 | 415.0/0.0 | 557.0/0.0 |
| style composed | 1069 | 435.2/0.0 | 429.0/0.0 | 578.0/0.0 |

## Repeat 1

- Resources: peak RSS 1685.56 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 2432.28 s (2.42 turns/s), disk peak conversation 7737760 bytes, disk sum conversations 72473848 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 5253.96 s
- Tokens returned per query (top-10 content, chars/4): mean 399.0, p50 396.0, p95 542.0

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.1839 | 0.3056 | 0.4477 | 0.3281 | 0.3288 | 30.60 | 38.26 | 52.23 | 367.2 | 891.0 |
| dialog | 1982 | 0.2605 | 0.4199 | 0.5776 | 0.3938 | 0.4237 | 45.31 | 54.19 | 68.82 | 245.9 | 489.3 |
| implicit | 1982 | 0.0801 | 0.1524 | 0.2807 | 0.1525 | 0.1745 | 18.06 | 26.03 | 40.62 | 361.4 | 672.4 |
| counterfactual | 1536 | 0.2982 | 0.4678 | 0.6129 | 0.4514 | 0.4699 | 47.20 | 55.73 | 69.92 | 430.2 | 781.2 |
| composed | 1069 | 0.0698 | 0.1444 | 0.2793 | 0.3548 | 0.2363 | 2.71 | 6.27 | 17.59 | 619.5 | 1371.1 |

## Repeat 2

- Resources: peak RSS 1690.56 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 1358.82 s (4.33 turns/s), disk peak conversation 7700800 bytes, disk sum conversations 72371232 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 3092.85 s
- Tokens returned per query (top-10 content, chars/4): mean 399.0, p50 396.0, p95 542.0

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.1839 | 0.3056 | 0.4477 | 0.3281 | 0.3288 | 30.60 | 38.26 | 52.23 | 216.6 | 554.1 |
| dialog | 1982 | 0.2605 | 0.4199 | 0.5776 | 0.3938 | 0.4237 | 45.31 | 54.19 | 68.82 | 158.8 | 271.4 |
| implicit | 1982 | 0.0801 | 0.1524 | 0.2807 | 0.1525 | 0.1745 | 18.06 | 26.03 | 40.62 | 210.7 | 375.6 |
| counterfactual | 1536 | 0.2982 | 0.4678 | 0.6129 | 0.4514 | 0.4699 | 47.20 | 55.73 | 69.92 | 283.4 | 444.7 |
| composed | 1069 | 0.0698 | 0.1444 | 0.2793 | 0.3548 | 0.2363 | 2.71 | 6.27 | 17.59 | 395.9 | 709.3 |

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

- Legend: protocol=`retrieval-only (adapted)`; embedder=`ibm-granite/granite-embedding-97m-multilingual-r2 fp32 onnx/model.onnx (hybrid FTS5+RRF)`; tokens/query: Tokens returned per query estimated as chars/4 (ceil(total returned runes / 4)) over the contents of the top-10 returned memory_search results; reported mean / p50 / p95.; shared bank: one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank
- Gates: leaks=n/a (no cross-bank leak scenario: each conversation runs in an isolated fresh temp SQLite DB with one bank; leaks=0 is not measured by a cross-bank test); abstention=n/a (LoCoMo-Conv queries all expect gold evidence; there are no unanswerable/abstention cases (empty-evidence rows are excluded queries, not abstention tests)); as_of=n/a (no as_of/time-filter query in LoCoMo-Conv; the adapter never passes as_of); lineage=n/a (no derived or superseded memories are created; only kind=turn turns are remembered, so there is no lineage/supersession expectation)
- Retrieval-only benchmark: no LLM answerer or judge; cost is $0.
- Ranking uses top-10 returned turn identities mapped only through `memory_read` `tags.turn_id`, with LoCoMo v1-compatible evidence canonicalization (`locomo.ResolveEvidence`).
- Complete-evidence five/short/long uses the same rule and Qwen3-0.6B tokenizer cutoffs as the LoCoMo v2 anchor.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- LoCoMo-Conv is a retrieval-only adaptation; dialog, implicit, counterfactual and composed styles are reported separately because counterfactual/composed queries can test reasoning beyond retrieval.
