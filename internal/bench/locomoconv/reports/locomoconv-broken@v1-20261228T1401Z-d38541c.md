# OpenLore LoCoMo-Conv retrieval-only audition

- Generated (UTC): `2026-12-28T15:39:30Z`
- Run id: `locomoconv-broken@v1-20261228T1401Z-d38541c`
- System: `broken-retrieval-disabled` (lexical-only=false)
- Legend: protocol=`retrieval-only (adapted)`; embedder=`ibm-granite/granite-embedding-97m-multilingual-r2 fp32 onnx/model.onnx (hybrid FTS5+RRF); retrieval disabled in scratch build (D5)`; tokens/query: Tokens returned per query estimated as chars/4 (ceil(total returned runes / 4)) over the contents of the top-10 returned memory_search results; reported mean / p50 / p95.; shared bank: one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank
- Gates: leaks=n/a (no cross-bank leak scenario: each conversation runs in an isolated fresh temp SQLite DB with one bank; leaks=0 is not measured by a cross-bank test); abstention=n/a (LoCoMo-Conv queries all expect gold evidence; there are no unanswerable/abstention cases (empty-evidence rows are excluded queries, not abstention tests)); as_of=n/a (no as_of/time-filter query in LoCoMo-Conv; the adapter never passes as_of); lineage=n/a (no derived or superseded memories are created; only kind=turn turns are remembered, so there is no lineage/supersession expectation)
- Retrieval note: scratch build (never committed) of the same commit with Store.Search patched to return an empty item list for any non-empty query (retrieval disabled); same granite fp32 hybrid bank configuration as main-hybrid; patch: internal/infra/sqlite/memory_service.go Search returns empty when strings.TrimSpace(input.Query) != ""
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `3c68cf8b670065359279270ae47f18173cb6a9b90b75f5d16eb24fb2c6d3c50e`
- Model: `ibm-granite/granite-embedding-97m-multilingual-r2` retrieval_mode=`hybrid` (hybrid configured via 'bank set-embedding --db <tmp> --bank default --model ibm-granite/granite-embedding-97m-multilingual-r2' on fresh DB)
- Model artifact: ONNX `onnx/model.onnx` precision `fp32` sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70` (390004608 bytes), model disk 415321540 bytes, dims 384
- Dataset: `locomo10_dialog` (MiuLab/LoCoMo-Conv @ `1925e924c36e632283ea91f2212157829f4e0e45`) sha256 `d23f955e103d7cc670bda28795bfc8a08968010f7962d643d8c3380bd2511dbc`, 6928601 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json
- Composed clusters: `locomo10_multimem_full` sha256 `4e9f1771d7a916fa7f55fb56fc4aeae6e2f4afc196de22ff5170f147f3531e95`, 1983103 bytes; URL https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json
- License: no LICENSE file in MiuLab/LoCoMo-Conv @ 1925e924 (owner should confirm use of this unlicensed derivative); underlying conversations/QA from snap-research/locomo (Maharana et al., 2024, LoCoMo) under CC BY-NC 4.0 https://creativecommons.org/licenses/by-nc/4.0/; cite both papers; dataset never committed
- Tokenizer: `Qwen/Qwen3-0.6B` revision `c1899de289a04d12100db370d81485cdf75e47ca` sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4` (exact, special_tokens=false, separator=newline)
- Retrieval: `memory_search` `limit=100`, ranking top-K=10
- Cost: USD 0 (retrieval-only; local embeddings; no LLM answerer or judge)
- Counts: conversations=10, sessions=272, turns_ingested=5882, queries_total=6581, queries_scored=6569, queries_excluded=12, unresolved_tokens=30, unresolved_questions=30, supportive_memory_entries=11878
- Repeats: 2; total runtime 5878.79 s; host linux/amd64

## Summary across repeats (mean / spread)

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.0/0.0 | 0.9/0.8 |
| style dialog | 1982 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.0/0.0 | 1.1/1.1 |
| style implicit | 1982 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.0/0.0 | 0.9/0.8 |
| style counterfactual | 1536 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.0/0.0 | 1.1/1.0 |
| style composed | 1069 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.1/0.0 | 0.6/0.5 |

## Tokens returned per query (top-10 content, chars/4)

| Scope | Questions | Mean mean/spread | p50 mean/spread | p95 mean/spread |
| --- | --- | --- | --- | --- |
| Overall | 6569 | 0.0/0.0 | 0.0/0.0 | 0.0/0.0 |
| style dialog | 1982 | 0.0/0.0 | 0.0/0.0 | 0.0/0.0 |
| style implicit | 1982 | 0.0/0.0 | 0.0/0.0 | 0.0/0.0 |
| style counterfactual | 1536 | 0.0/0.0 | 0.0/0.0 | 0.0/0.0 |
| style composed | 1069 | 0.0/0.0 | 0.0/0.0 | 0.0/0.0 |

## Repeat 1

- Resources: peak RSS 1414.73 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 3447.08 s (1.71 turns/s), disk peak conversation 7729568 bytes, disk sum conversations 72621448 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 3533.96 s
- Tokens returned per query (top-10 content, chars/4): mean 0.0, p50 0.0, p95 0.0

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 1.3 |
| dialog | 1982 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 1.6 |
| implicit | 1982 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 1.3 |
| counterfactual | 1536 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 1.6 |
| composed | 1069 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 0.9 |

## Repeat 2

- Resources: peak RSS 1592.28 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 2286.14 s (2.57 turns/s), disk peak conversation 7688560 bytes, disk sum conversations 72285168 bytes (sum of regular file bytes in each per-conversation temp dir after ingest/search and before MCP shutdown (SQLite DB + journal); temp dirs removed afterwards), runtime 2344.83 s
- Tokens returned per query (top-10 content, chars/4): mean 0.0, p50 0.0, p95 0.0

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| overall | 6569 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.0 | 0.5 |
| dialog | 1982 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.0 | 0.5 |
| implicit | 1982 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.0 | 0.5 |
| counterfactual | 1536 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.0 | 0.6 |
| composed | 1069 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.0 | 0.4 |

## By conversation (last repeat)

| Sample | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 617 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-30 | 327 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-41 | 623 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-42 | 863 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-43 | 788 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-44 | 534 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-47 | 616 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-48 | 809 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-49 | 746 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-50 | 646 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |

## Unresolved evidence (last repeat)

30 unresolved tokens; see JSON report for full rows.

## Notes

- Legend: protocol=`retrieval-only (adapted)`; embedder=`ibm-granite/granite-embedding-97m-multilingual-r2 fp32 onnx/model.onnx (hybrid FTS5+RRF); retrieval disabled in scratch build (D5)`; tokens/query: Tokens returned per query estimated as chars/4 (ceil(total returned runes / 4)) over the contents of the top-10 returned memory_search results; reported mean / p50 / p95.; shared bank: one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank
- Gates: leaks=n/a (no cross-bank leak scenario: each conversation runs in an isolated fresh temp SQLite DB with one bank; leaks=0 is not measured by a cross-bank test); abstention=n/a (LoCoMo-Conv queries all expect gold evidence; there are no unanswerable/abstention cases (empty-evidence rows are excluded queries, not abstention tests)); as_of=n/a (no as_of/time-filter query in LoCoMo-Conv; the adapter never passes as_of); lineage=n/a (no derived or superseded memories are created; only kind=turn turns are remembered, so there is no lineage/supersession expectation)
- Retrieval-only benchmark: no LLM answerer or judge; cost is $0.
- Ranking uses top-10 returned turn identities mapped only through `memory_read` `tags.turn_id`, with LoCoMo v1-compatible evidence canonicalization (`locomo.ResolveEvidence`).
- Complete-evidence five/short/long uses the same rule and Qwen3-0.6B tokenizer cutoffs as the LoCoMo v2 anchor.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- LoCoMo-Conv is a retrieval-only adaptation; dialog, implicit, counterfactual and composed styles are reported separately because counterfactual/composed queries can test reasoning beyond retrieval.
