# OpenLore on the AgentMemory LoCoMo retrieval benchmark

_Dated snapshot: 2026-12-22. Companion to the immutable report
[`locomo-retrieval-v2.{json,md}`](../reports/locomo-retrieval-v2.md); full rules and reproduction are in
the [benchmark README](../README.md). Updated 2026-12-25 with the equal-precision embedding comparison and
the owner decision making granite fp32 the default model; the baseline tables below remain the 2026-12-22
v2 snapshot._

OpenLore is an early **beta** (pre-1.0, 0.x; first public beta v0.1.0). This benchmark is not a launch
claim: its purpose is **historical improvement**. It is a dated, immutable baseline log: each future
improvement runs the same rules and appends a new dated report and row, so progress stays comparable.

## What the external benchmark measures

On 2026-12-12 AgentMemory published a **retrieval-only** comparison over LoCoMo (10 conversations, 5,882
turns, 1,531 questions): the text a memory system puts in the prompt must contain **every cited evidence
turn in full**; no LLM answerer or judge is involved, so this is not LoCoMo QA F1 and not a vendor "J"
score. The external run covered AgentMemory's own hybrid/lexical builds plus Mem0, LangGraph InMemoryStore,
Supermemory, Hindsight and a SQLite FTS5 baseline; the tables below compare OpenLore against the five other
external systems. Systems returned up to 100 passages each, scored at first 5 results (`five`), first 400
tokens (`short`) and first 1,200 tokens (`long`).

## Rules we replicated

- **1,531-question set**: 1,540 non-adversarial minus 4 empty-evidence minus 5 unresolved turn IDs under
  **strict raw evidence matching** (split on `;`/whitespace, raw token compared to ingested `dia_id`, no
  zero-pad canonicalization; unresolved: `D10:19`, `D`, `D:11:26`, `D4:36`, `D30:05`). Any unresolved
  token excludes the question; all 9 exclusions are listed in the report. Category counts: single-hop
  840, temporal 320, multi-hop 279, open-domain 92 (matching published ones).
- **Complete-evidence hit**: after whitespace normalization, returned text contains every cited evidence
  turn in full (identical text can satisfy multiple citations), matched against the full turn text.
- **One search per question**: `memory_search {query, limit: 100}`; returned text is each result's
  `content` field in rank order.
- **Token cutoffs**: join results with newline separators and take the first 400 / 1,200 tokens with the
  Qwen3-0.6B tokenizer (revision `c1899de289a04d12100db370d81485cdf75e47ca`, no special tokens). The exact
  `tokenizer.json` (SHA-256 `aeb13307...`) is loaded from outside the repo and never committed; the
  pure-Go implementation is pinned by reference-token tests in the harness.

## Results vs the external published snapshot

All counts are hits out of 1,531. OpenLore is our v2 run; other rows are the **external published
snapshot from 2026-12-12, not re-run by us** (<https://www.agent-memory.dev/research/locomo-retrieval>;
run record <https://www.agent-memory.dev/comparison-runs.json>, revision `b1bf403b4a255fe4e617e3639e28fa17106edd61`,
SHA-256 `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`), re-verified before publishing.

| System | Source | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| **OpenLore** | this report (v2) | **877 (57.28%)** | **662 (43.24%)** | **457 (29.85%)** |
| Engram (v3.9.0) | this repo ([external adapter run](../reports/locomo-retrieval-engram-v2.md)) | 792 (51.73%) | 736 (48.07%) | 613 (40.04%) |
| Mem0 | external snapshot | 1,081 (70.61%) | 914 (59.70%) | 822 (53.69%) |
| LangGraph InMemoryStore | external snapshot | 1,055 (68.91%) | 833 (54.41%) | 671 (43.83%) |
| Supermemory | external snapshot | 1,035 (67.60%) | 850 (55.52%) | 680 (44.42%) |
| Hindsight | external snapshot | 952 (62.18%) | 555 (36.25%) | 350 (22.86%) |
| SQLite FTS5 (keyword baseline) | external snapshot | 939 (61.33%) | 768 (50.16%) | 655 (42.78%) |

_System definitions from the run record:_ `LangGraph InMemoryStore`: LangGraph InMemoryStore (`langgraph-checkpoint 4.3.2`), one item per turn or passage, BGE cosine search within one namespace at a time. `SQLite FTS5 (keyword baseline)`: SQLite FTS5 full-text baseline (Porter stemming, OR query, rank then row ID).

OpenLore trails all five external systems shown at 1,200 tokens (closest: SQLite FTS5 (keyword baseline),
−62 hits / −4.05 pp) and sits above only Hindsight at 400 tokens and 5 results (+107 / +6.99 pp). Coverage
grows with the budget: 457 → 662 → 877 hits (+205 five→short, +215 short→long).

Engram v3.9.0 is our own parallel external adapter run under the same 1,531-question rules (not the
2026-12-12 external snapshot): it scores 792 (51.73%) / 736 (48.07%) / 613 (40.04%) at long / short / five
and ranks R@1 0.2524, R@3 0.3814, R@10 0.5061, MRR 0.3650, nDCG@10 0.3841; see its
[report](../reports/locomo-retrieval-engram-v2.md). Its default search is relevance-ranked keyword FTS5,
capped at 20 returned results per query.

## Per-category reading (long cutoff, 1,200 tokens)

| Category | Questions | OpenLore | Best external |
| --- | --- | --- | --- |
| single-hop | 840 | 602 (71.67%) | 682 (81.19%, Mem0) |
| temporal | 320 | 218 (68.12%) | 262 (81.88%, Mem0) |
| multi-hop | 279 | 37 (13.26%) | 97 (34.77%, Mem0) |
| open-domain | 92 | 20 (21.74%) | 42 (45.65%, LangGraph InMemoryStore) |

- **Single-hop** is our strongest: 602/840, 6 hits behind Hindsight (608) and 23 behind SQLite FTS5 (625) at
  long; at short/five we beat only Hindsight. **Temporal**
  is last of the six shown at long (218/320, 4.38 pp behind SQLite FTS5's 232) and above only Hindsight at five (121/320, 37.81%).
- **Multi-hop** is our clearest weakness: 37/279 (13.26%) at long, 15 (5.38%) at short, 4 (1.43%) at
  five. Best external is Mem0 at 97/279 (34.77%); we trail it by −60 hits / −21.51 pp (SQLite FTS5 57/279 is −20 / −7.17 pp).
- **Open-domain**: 20/92 (21.74%) at long vs SQLite FTS5 25 (27.17%) (closest external) and best external LangGraph InMemoryStore 42 (45.65%).

## Ranking metrics, latency and runtime

The v2 report keeps the v1 per-turn ranking metrics on the same 1,536-question set (canonical
resolution, top 10 of the same `limit: 100` response); identical to v1: Recall@1 0.1340, Recall@3 0.2606,
Recall@10 0.4241, MRR 0.2399, nDCG@10 0.2737.

**Latency** (`memory_search` only, 1,536 queries, host/load dependent): mean **248.725 ms**, p50
**177.111 ms**, **p95 604.586 ms**; p99 is not recorded by the current harness. Higher latency vs v1 comes
from returning up to 100 results per search (`limit: 100`). The extra `memory_read` lookups that map result
ids to turns happen outside the timed `memory_search` window, so they explain total runtime (**2,460.06 s**),
not the latency stat. Run details (binary SHA-256 `0b75c8d6...`, dataset `79fa87e9...`, baseline model
`intfloat/multilingual-e5-small`, tokenizer SHA-256) are in the report metadata.

## Embedding model update: granite fp32 default (2026-12-25)

The baseline runs above used `intfloat/multilingual-e5-small` (then the default). On 2026-12-25 the owner
made **granite fp32** the default embedding model: `ibm-granite/granite-embedding-97m-multilingual-r2` with
ONNX `onnx/model.onnx` (dim 384, fp32 first candidate). Full measurements, artifact hashes, resources and
the throughput-inversion analysis are in the
[embedding comparison report](../reports/embedding-granite-97m-vs-e5-small.md)
([JSON](../reports/embedding-granite-97m-vs-e5-small.json)). Alternatives remain selectable via
`--model`/`--model-file`: e5 fp32 (`intfloat/multilingual-e5-small`, `onnx/model.onnx`) and e5 qint8
(`onnx/model_qint8_avx512_vnni.onnx` via `--model-file`); granite qint8 (`onnx/model_quint8_avx2.onnx`)
is also available via `--model-file`.

Equal-precision LoCoMo v2 runs (same harness/rules, new dated reports; the historical v2 baseline report is
unmodified):

| Artifact | ONNX file (precision) | five / short / long | R@1 | MRR | Peak RSS (MiB) | Search p50 (ms) | Report |
| --- | --- | --- | --- | --- | --- | --- | --- |
| e5 fp32 (baseline) | `onnx/model.onnx` (fp32) | 457 / 662 / 877 | 0.1340 | 0.2399 | 2134.87 | 108.7 | [`locomo-retrieval-v2-embedding-e5-small.md`](../reports/locomo-retrieval-v2-embedding-e5-small.md) |
| e5 qint8 | `onnx/model_qint8_avx512_vnni.onnx` (qint8) | 474 / 672 / 882 | 0.1458 | 0.2527 | 827.10 | 220.1 | [`locomo-retrieval-v2-embedding-e5-small-qint8.md`](../reports/locomo-retrieval-v2-embedding-e5-small-qint8.md) |
| granite fp32 (new default) | `onnx/model.onnx` (fp32) | 538 / 723 / 907 | 0.1857 | 0.3000 | 1662.01 | 132.3 | [`locomo-retrieval-v2-embedding-granite-97m-r2-fp32.md`](../reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.md) |
| granite qint8 | `onnx/model_quint8_avx2.onnx` (qint8) | 539 / 717 / 911 | 0.1837 | 0.2994 | 736.98 | 449.5 | [`locomo-retrieval-v2-embedding-granite-97m-r2.md`](../reports/locomo-retrieval-v2-embedding-granite-97m-r2.md) |

- **Equal precision at fp32:** granite fp32 beats e5 fp32 by +81/+61/+30 hits (five/short/long; +81 five =
  +5.29 pp), R@1 0.186 vs 0.134, MRR 0.3000 vs 0.2399, with **1.28x less peak RSS** (1662 vs 2135 MiB) and
  **1.22x higher search p50** (132.3 vs 108.7 ms; ~1.39x slower overall runtime).
- **Equal precision at qint8:** granite qint8 beats e5 qint8 by +65/+45/+29 hits, with **1.12x less peak
  RSS** (737 vs 827 MiB) and **2.16x slower runtime**.
- **Quantization trade:** in this pure-Go GoMLX stack quantization is a latency-for-RAM trade in both
  models (e5 qint8: RSS 2135 → 827 MiB, ~2.17x slower; granite qint8: RSS 1662 → 737 MiB, ~3.37x slower),
  with quality near parity. At fp32, granite has better quality, lower RSS and similar p50, which is why the
  owner chose granite fp32 as the default; e5 fp32 and e5 qint8 remain supported alternatives.
- **Decision framing:** LoCoMo v2/v3 remain the decision metrics (granite also wins every v2/v3
  complete-evidence cutoff and ranking metric; v3 e5 567/767/1021 vs granite 632/825/1055). The Spanish v1.1
  evals remain regression/invariant checks only, not a quality verdict.
- **Existing banks:** the bank guard matches model id and dim, so existing e5 banks
  (`intfloat/multilingual-e5-small`, dim 384) still load unchanged; however their stored vectors are in
  e5-space while new queries embed in granite-space, so retrieval quality degrades. Re-embed with
  `openlore bank set-embedding --db <path> --bank <name>` when moving to the new default; there is no
  automatic migration or database rewrite (use `--clear` to opt out to lexical-only).
- **Hugot fallback note:** under hugot v0.9.1 granite fp32 fails the ModernBERT dynamic-axes compile and
  falls back to concrete shape/padding, printing a warning to stdout. The measured granite fp32 run used
  this fallback path; commit `6c1796e` isolates `openlore mcp` stdout to JSON-RPC so the warning no longer
  corrupts protocol output, and stays a separate commit.

## Caveats

- Engram is an external system run by our adapter (`title` = `dia_id`, `content` = turn text, `type` =
  `manual`, one search per question with `limit: 100` requested, hard-capped at 20 results by Engram
  v3.9.0; keyword FTS5 relevance default, no embeddings), not the external snapshot; see its
  [report](../reports/locomo-retrieval-engram-v2.md).
- External rows are a published snapshot (2026-12-12), not re-run by us. Same rules, different systems:
  OpenLore returns one turn per memory item (raw turn text, no chunking, passage expansion or reranking);
  external systems use their own chunking/expansion, so this is not an equal-retrieval-unit comparison.
- The committed immutable [`locomo-retrieval-v2.{json,md}`](../reports/locomo-retrieval-v2.md) retains the
  complete external snapshot, including the AgentMemory (hybrid) row (1,111 / 917 / 770 at 1,200 / 400 / 5).
  The presentation tables above omit that row by explicit owner presentation choice; the report is unmodified.
- Retrieval-only and text-only: no LLM judge, no QA F1; 1,226 image captions ignored; 10 conversations
  is a small sample. v2 excludes 9 questions; v1 scored 1,536 with canonical resolution (v1 report
  untouched). Cutoffs use the exact pinned Qwen3-0.6B asset. OpenLore is a beta; baseline, not finish line.

## What comes next

Candidates for future runs (same rules, new dated report and row appended): multi-hop and open-domain coverage, short-budget ranking (5 results / 400 tokens), and lower `limit: 100` latency. This slice is additive measurement tooling only; engine changes are separate.

## Historical improvement log

Reports are immutable dated snapshots; future improvements append new dated reports and rows here,
never rewriting past numbers.

| Date (UTC) | Artifact | Change / result |
| --- | --- | --- |
| 2026-12-22 | [`locomo-retrieval-v1.{json,md}`](../reports/locomo-retrieval-v1.md) | Initial retrieval-only baseline (v1 rules, 1,536 questions): R@10 0.4241, MRR 0.2399, nDCG@10 0.2737. |
| 2026-12-22 | [`locomo-retrieval-v2.{json,md}`](../reports/locomo-retrieval-v2.md) + this article | AgentMemory complete-evidence replication (1,531 questions): five 457 (29.85%), short 662 (43.24%), long 877 (57.28%); ranking unchanged from v1. |
| 2026-12-23 | [`locomo-retrieval-engram-v2.{json,md}`](../reports/locomo-retrieval-engram-v2.md) | Engram v3.9.0 external adapter run (relevance-default search): five 613 (40.04%), short 736 (48.07%), long 792 (51.73%); ranking R@1 0.2524, R@3 0.3814, R@10 0.5061, MRR 0.3650, nDCG@10 0.3841. |
| 2026-12-25 | [embedding comparison](../reports/embedding-granite-97m-vs-e5-small.md) / [`locomo-retrieval-v2-embedding-granite-97m-r2-fp32.{json,md}`](../reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.md) | Equal-precision embedding runs; owner makes granite fp32 the default: five 538 (35.14%), short 723 (47.22%), long 907 (59.24%), R@1 0.1857, MRR 0.3000, RSS 1662 MiB, p50 132.3 ms; e5 fp32/qint8 remain alternatives. |

## Reproduce and citations

Reproduction commands (build, model pull, dataset and tokenizer download, `openlore-bench locomo-v2`) are
in the [benchmark README](../README.md). Run metadata: binary `openlore dev` SHA-256
`0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8`; dataset `locomo10` (`snap-research/locomo`
@ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`) SHA-256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`,
2,805,274 bytes; tokenizer Qwen3-0.6B revision `c1899de289a04d12100db370d81485cdf75e47ca` (`tokenizer.json`
SHA-256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, exact).

Citations: AgentMemory article (Rohit Ghumare, 2026-12-12) <https://www.agent-memory.dev/research/locomo-retrieval>;
run record (revision and SHA-256 above); overlap counts
<https://www.agent-memory.dev/locomo-overlap-2026-12-12.json>, SHA-256
`8f34eeeed7645ee7fc39de7eddc4e706380100564998f6f67b9970128af51977`; immutable reports
[`locomo-retrieval-v2.json`](../reports/locomo-retrieval-v2.json) / [`.md`](../reports/locomo-retrieval-v2.md),
[`locomo-retrieval-v1.json`](../reports/locomo-retrieval-v1.json) / [`.md`](../reports/locomo-retrieval-v1.md).
