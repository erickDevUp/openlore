# OpenLore on the AgentMemory LoCoMo retrieval benchmark

_Dated snapshot: 2026-12-22. Companion to the immutable report
[`bench/locomo/reports/locomo-retrieval-v2.{json,md}`](../reports/locomo-retrieval-v2.md)
and the [benchmark README](../README.md)._

This article puts OpenLore in the same table as the external AgentMemory LoCoMo
retrieval comparison published on 2026-12-12. It explains what that benchmark
measures, the exact rules, how we replicated them, our results next to the
published snapshot, where we are close or behind, and what comes next.

## What the external benchmark measures

On 2026-12-12 AgentMemory published a **retrieval-only** comparison over
LoCoMo: ten conversations, 5,882 turns, 1,531 questions. For each question it
asks whether the text a memory system would place in the prompt contains
**every turn the dataset cites, in full** — no LLM answerer, no judge, no
answer-generation step. It is a measure of memory retrieval and context
packing, not LoCoMo QA F1 and not a vendor "J" score.

The published run record compares AgentMemory (hybrid and lexical development
builds), Mem0 2.2.1, LangGraph InMemoryStore, Supermemory 0.0.9, Hindsight API
1.3.2 and a SQLite FTS5 baseline. Each system returned up to 100 passages per
question and was scored under the same three cutoffs:

- `five`: first 5 results.
- `short`: first 400 tokens.
- `long`: first 1,200 tokens.

Sources (snapshot 2026-12-12):

- Article: <https://www.agent-memory.dev/research/locomo-retrieval> (Rohit
  Ghumare, 2026-12-12).
- Run record: <https://www.agent-memory.dev/comparison-runs.json>, revision
  `b1bf403b4a255fe4e617e3639e28fa17106edd61`, fetched SHA-256
  `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`.
- Overlap counts: <https://www.agent-memory.dev/locomo-overlap-2026-12-12.json>,
  fetched SHA-256
  `8f34eeeed7645ee7fc39de7eddc4e706380100564998f6f67b9970128af51977`.

**All external figures in this article and in the v2 report were re-verified
against the fetched run record before publishing.** They are published snapshot
values, not re-run by us.

## Exact rules and how we replicated them

| Rule | External benchmark | Our v2 implementation |
| --- | --- | --- |
| Question set | 1,531 = 1,540 non-adversarial − 4 empty evidence − 5 unresolved turn IDs | Same derivation from `locomo10.json`: 1,540 non-adversarial (category ≠ 5), 4 with `evidence: []`, 5 with unresolved raw tokens; strict raw token matching (split on `;`/whitespace, compare raw token verbatim to ingested `dia_id`s, **no zero-pad canonicalization**; `D30:05` stays unresolved). Any unresolved token excludes the question. All 9 exclusions are listed in the report. |
| Questions per search | One retrieval per question, up to 100 passages | One `memory_search {query: question, limit: 100}` per question. Returned text is the `content` field of each item in rank order. |
| Cutoffs | First 5 results; first 400 tokens; first 1,200 tokens | Same three cutoffs derived from the ordered result list. Token cutoffs join the results with newline separators and take the first N tokens of the joined text. |
| Tokenizer | Qwen3-0.6B at revision `c1899de289a04d12100db370d81485cdf75e47ca`, newline separators, no special tokens | Pure-Go byte-level BPE implementation of the same `tokenizer.json` (revision `c1899de289a04d12100db370d81485cdf75e47ca`, `tokenizer.json` SHA-256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, no special tokens). Loaded at run time from outside the repository; the asset is never committed. Token-for-token validated against the HuggingFace `tokenizers` library on 1,567 LoCoMo and edge-case strings. |
| Hit | Whitespace-normalized returned text contains every cited source text in full; identical text can satisfy multiple citations | Same rule, applied to the full `text` of each cited turn in that conversation (domain-aware complete-evidence matching against turn texts, not token overlap). Whitespace runs collapse to one space and both ends are trimmed. |
| No LLM | No answer generation or judge | No LLM answerer or judge. |

Our question-set classification reproduces the published counts exactly: 1,531
scored questions with category counts **single-hop 840, temporal 320, multi-hop
279, open-domain 92** — identical to the external category counts. The 5
unresolved raw tokens are `D10:19` (conv-42, multi-hop), `D` (conv-42,
single-hop), `D:11:26` (conv-43, multi-hop), `D4:36` (conv-47, multi-hop) and
`D30:05` (conv-50, temporal). The 4 empty-evidence questions are all
open-domain. All 9 exclusions are listed in the v2 report.

Run configuration (metadata recorded in
[`locomo-retrieval-v2.json`](../reports/locomo-retrieval-v2.json)):

- OpenLore binary SHA-256
  `0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8`
  (`openlore dev`), pure Go, `CGO_ENABLED=0`, `GOMAXPROCS=2`, linux/amd64.
- Embedding model `intfloat/multilingual-e5-small`, fresh SQLite DB per
  conversation, default hybrid bank (`top_k=10`), `memory_search` `limit=100`.
- Dataset `locomo10.json` (`snap-research/locomo` @
  `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`), SHA-256
  `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`, 2,805,274
  bytes. Never committed.
- 10 conversations, 5,882 turns ingested; 1,536 `memory_search` calls (the
  1,531 complete-evidence questions plus the 5 unresolved-evidence questions
  for the ranking section; the 4 empty-evidence questions are never queried).
- Runtime 2,460.06 s (~41 min); `memory_search` latency mean 248.725 ms,
  p50 177.111 ms, p95 604.586 ms (single host, host/load dependent).

## Results: our numbers vs the published snapshot

All counts are hits out of the same 1,531 questions. The OpenLore row is our
v2 run; the other rows are the external published snapshot (not re-run by us).

| System | Source | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| **OpenLore** | this report (v2) | **877 (57.28%)** | **662 (43.24%)** | **457 (29.85%)** |
| AgentMemory (hybrid) | external snapshot | 1,111 (72.57%) | 917 (59.90%) | 770 (50.29%) |
| Mem0 | external snapshot | 1,081 (70.61%) | 914 (59.70%) | 822 (53.69%) |
| LangGraph | external snapshot | 1,055 (68.91%) | 833 (54.41%) | 671 (43.83%) |
| Supermemory | external snapshot | 1,035 (67.60%) | 850 (55.52%) | 680 (44.42%) |
| Hindsight | external snapshot | 952 (62.18%) | 555 (36.25%) | 350 (22.86%) |
| their `sqlite` baseline | external snapshot | 939 (61.33%) | 768 (50.16%) | 655 (42.78%) |

How to read our placement:

- **1,200 tokens:** 877/1,531 (57.28%). We trail all six published systems. The
  gap is smallest against their SQLite FTS5 baseline (939, 61.33%; −62 hits,
  −4.05 pp) and Hindsight (952, 62.18%; −75, −4.90 pp), and widest against
  AgentMemory hybrid (1,111, 72.57%; −234, −15.28 pp).
- **400 tokens:** 662/1,531 (43.24%). We are above Hindsight (555, 36.25%;
  +107, +6.99 pp) and below the other five, with the SQLite baseline next at
  768 (50.16%; −106, −6.92 pp).
- **5 results:** 457/1,531 (29.85%). Same shape: above Hindsight (350, 22.86%;
  +107, +6.99 pp), below the other five, next being the SQLite baseline at 655
  (42.78%; −198, −12.93 pp) and AgentMemory hybrid at 770 (50.29%; −313,
  −20.44 pp).

The ordering matters: OpenLore's coverage grows from 29.85% at five results to
43.24% at 400 tokens and 57.28% at 1,200 tokens (+179 hits from five to short,
+215 from short to long). Like the external systems, most of the evidence
recovered is already in the returned ranking — it just needs more of the list
or more of the token budget to appear. The main gap is therefore both ranking
quality (which turns reach the top 5) and complete-evidence coverage across
multiple turns within the token budget.

### Ranking metrics for continuity (v1-compatible)

The v2 report keeps the v1 per-turn ranking metrics on the same 1,536-question
set (canonical resolution, top 10 of the same limit-100 response):

| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| 1,536 | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |

These values are **identical to the v1 baseline** in
[`locomo-retrieval-v1.json`](../reports/locomo-retrieval-v1.json), which
confirms two things: raising `memory_search` from `limit=10` to `limit=100`
does not change the top-10 ranking (the ranking is fused before the limit is
applied), and the v1 history remains directly comparable. Per category:
multi-hop R@10 0.1350, temporal 0.5511, open-domain 0.1582, single-hop 0.5016.

## Per-category reading: where we are close and where we are behind

| Category | Questions | OpenLore long | AgentMemory hybrid long | Δ long | OpenLore short | OpenLore five |
| --- | --- | --- | --- | --- | --- | --- |
| single-hop | 840 | 602 (71.67%) | 726 (86.43%) | −124 (−14.76 pp) | 463 (55.12%) | 324 (38.57%) |
| temporal | 320 | 218 (68.12%) | 256 (80.00%) | −38 (−11.88 pp) | 173 (54.06%) | 121 (37.81%) |
| multi-hop | 279 | 37 (13.26%) | 93 (33.33%) | −56 (−20.07 pp) | 15 (5.38%) | 4 (1.43%) |
| open-domain | 92 | 20 (21.74%) | 36 (39.13%) | −16 (−17.39 pp) | 11 (11.96%) | 8 (8.70%) |

External per-category AgentMemory hybrid figures are from the same published
run record; our counts are from the v2 report.

- **Single-hop — our strongest category, closest at the long cutoff.** 602/840
  (71.67%) at 1,200 tokens, only 6 hits behind Hindsight (608, 72.38%) and 23
  behind the SQLite baseline (625, 74.40%), though 14.76 pp behind AgentMemory
  hybrid. At 400 tokens and 5 results we beat Hindsight (+94 and +80 hits) but
  trail the other five systems (e.g. −124 hits / −14.76 pp vs SQLite at five).
  Single-hop questions usually need one cited turn, and OpenLore stores each
  turn as its own memory item, so once the right turn is ranked within the
  budget the complete-evidence hit is immediate. The remaining gap is mostly
  ranking the right turn higher.
- **Temporal — mid-pack at long, weaker in short budgets.** 218/320 (68.12%) at
  1,200 tokens, 4.38 pp behind the SQLite baseline and 11.88 pp behind
  AgentMemory hybrid. At 400 tokens and 5 results we are above Hindsight (+24,
  +35 hits) but behind the other five (e.g. −61 hits / −19.06 pp vs SQLite at
  five). Temporal questions are the best-ranked category in our ranking
  metrics (R@10 0.5511), which is why the long-token view is comparatively
  strong; the five-result view still loses when two evidence turns must both
  land near the top.
- **Multi-hop — our clearest weakness.** 37/279 (13.26%) at 1,200 tokens,
  15/279 (5.38%) at 400 tokens, and only 4/279 (1.43%) at 5 results. Even the
  best external system reaches 93/279 (33.33%), so we are 20.07 pp behind
  AgentMemory hybrid and 7.17 pp behind the SQLite baseline at long. Multi-hop
  questions cite several turns (often 3–7 in the 5 unresolved examples alone),
  and complete-evidence requires all of them in the returned text. Our ranking
  metrics agree: multi-hop R@10 is only 0.1350, so even before the token budget
  the turns are not reaching the top of the list.
- **Open-domain — small but far behind.** 20/92 (21.74%) at 1,200 tokens,
  11/92 (11.96%) at 400 tokens, 8/92 (8.70%) at 5 results. Closest external is
  the SQLite baseline (25, 27.17% at long; −5 hits, −5.43 pp); AgentMemory
  hybrid is 36 (39.13%; −17.39 pp). Evidence for these questions is often
  spread across turns that do not share the question's surface vocabulary.

Overall, we are **close to the published pack on single-hop at 1,200 tokens**
(within 3 pp of the SQLite baseline and 5 pp of Hindsight) and **behind
everywhere else**, with multi-hop and open-domain the largest gaps. At the 5
results and 400 token cutoffs we sit above only Hindsight.

## Caveats

- **External figures are a published snapshot, not re-run by us.** They come
  from the 2026-12-12 AgentMemory run record (revision `b1bf403b`, SHA-256
  above), verified against the fetched JSON. We did not run the other systems.
- **Same rules, different systems.** OpenLore returns one memory item per
  turn (the raw turn `text` as `content`), with no passage expansion, neighbor
  turns, chunking or reranking. The external systems use their own chunking and
  passage expansion (AgentMemory, for example, expands neighbors and reranks
  with a local MiniLM model). The comparison is under identical scoring rules,
  not identical retrieval units.
- **Text-only ingestion.** 1,226 LoCoMo turns carry image captions
  (`blip_caption`), which are ignored; only the turn `text` is stored.
- **Small dataset.** 10 conversations, 272 sessions, 5,882 turns, 1,531 v2
  questions. Treat differences of a few questions carefully.
- **Token cutoffs depend on the exact tokenizer asset.** Qwen3-0.6B
  `tokenizer.json` at revision `c1899de...` (SHA-256 recorded in the report) is
  loaded from outside the repo and never committed. Cutoffs are exact, not
  approximate.
- **v1 vs v2 question set.** v2 excludes 9 questions (4 empty evidence, 5
  unresolved raw tokens including `D30:05`, which v1 canonicalized to
  `D30:5`). v1 scored 1,536 questions; the v2 ranking section keeps that set
  for continuity, so the ranking numbers match v1 exactly.
- **Latency and runtime.** The v2 run took 2,460.06 s vs 1,258.82 s for v1
  (`memory_search` mean 248.725 ms vs 108.652 ms), because each query returns
  up to 100 items and every returned id is resolved via `memory_read` for the
  ranking section. Latency is host and load dependent.
- **No LLM judge.** This is not LoCoMo QA F1 and not vendor "J".

## What comes next

These are candidate improvements, not part of this benchmark slice (which is
additive measurement tooling only). Any future run must keep the same rules so
numbers stay comparable, and appends a new dated report.

1. **Multi-hop and open-domain coverage.** These two categories account for the
   largest gaps. Ideas to evaluate: better multi-turn query expansion,
   diversity-aware candidate selection, and neighbor-turn expansion (the
   external AgentMemory hybrid relies on local neighbor expansion). Each needs
   its own engine/retrieval change and separate verification; this slice does
   not touch engine code.
2. **Short-budget ranking.** At 5 results and 400 tokens we trail the pack
   except Hindsight. Improving top-5 precision on single-hop and temporal
   questions would raise both cutoffs at once.
3. **Latency of limit-100 runs.** Returning 100 results and reading each id
   costs more than v1; resolving turn ids in bulk or avoiding per-id reads for
   ranking continuity would cut runtime without changing scores.
4. **Keep history immutable.** New reports (v3, …) and new dated rows here;
   never rewrite v1/v2 numbers.

### Historical improvement log

| Date (UTC) | Artifact | Change / result |
| --- | --- | --- |
| 2026-12-22 | [`locomo-retrieval-v1.{json,md}`](../reports/locomo-retrieval-v1.md) | Initial retrieval-only baseline (v1 rules, 1,536 questions): R@10 0.4241, MRR 0.2399, nDCG@10 0.2737. |
| 2026-12-22 | [`locomo-retrieval-v2.{json,md}`](../reports/locomo-retrieval-v2.md) + this article | AgentMemory complete-evidence replication (1,531 questions): five 457 (29.85%), short 662 (43.24%), long 877 (57.28%); ranking metrics unchanged from v1. |

Future improvements append rows here; past rows are not edited.

## Reproduce

```sh
# 1. Build the binary under test (pure Go).
CGO_ENABLED=0 go build -o /tmp/openlore/openlore ./cmd/openlore

# 2. Prefetch the embedding model into a cache outside the repo.
OPENLORE_MODEL_CACHE=/tmp/openlore-models /tmp/openlore/openlore model pull

# 3. Download the pinned dataset (never committed; sha256 verified by harness).
curl -L -o /tmp/locomo/locomo10.json \
  https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json
sha256sum /tmp/locomo/locomo10.json  # 79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4

# 4. Download the Qwen3-0.6B tokenizer asset (never committed; sha256 recorded).
curl -L -o /tmp/qwen3-tokenizer/tokenizer.json \
  https://huggingface.co/Qwen/Qwen3-0.6B/resolve/c1899de289a04d12100db370d81485cdf75e47ca/tokenizer.json
sha256sum /tmp/qwen3-tokenizer/tokenizer.json  # aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4

# 5. Run v2 (writes new files; never overwrite committed reports).
OPENLORE_MODEL_CACHE=/tmp/openlore-models GOMAXPROCS=2 \
  go run ./cmd/openlore-bench locomo-v2 \
  --openlore /tmp/openlore/openlore \
  --dataset /tmp/locomo/locomo10.json \
  --tokenizer /tmp/qwen3-tokenizer/tokenizer.json \
  --out-json bench/locomo/reports/locomo-retrieval-v2.json \
  --out-md bench/locomo/reports/locomo-retrieval-v2.md \
  --work-dir /tmp/openlore-locomo-work
```

The legacy v1 run is `go run ./cmd/openlore-bench locomo` without
`--tokenizer`. The harness checks the dataset SHA-256, runs `openlore
--version`, records the binary SHA-256 and tokenizer SHA-256, creates a fresh
temp SQLite DB per conversation outside the repository, and removes each temp
dir afterwards. See the [benchmark README](../README.md) for the full metric
definitions and caveats.

## Citations

- AgentMemory, "Where AgentMemory ranked first on LoCoMo" (Rohit Ghumare,
  2026-12-12): <https://www.agent-memory.dev/research/locomo-retrieval>
- AgentMemory comparison run record, revision
  `b1bf403b4a255fe4e617e3639e28fa17106edd61`:
  <https://www.agent-memory.dev/comparison-runs.json> (fetched SHA-256
  `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`)
- AgentMemory overlap counts:
  <https://www.agent-memory.dev/locomo-overlap-2026-12-12.json> (fetched
  SHA-256 `8f34eeeed7645ee7fc39de7eddc4e706380100564998f6f67b9970128af51977`)
- LoCoMo dataset, `snap-research/locomo` @
  `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`, `data/locomo10.json`, SHA-256
  `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`
- Qwen3-0.6B tokenizer, revision
  `c1899de289a04d12100db370d81485cdf75e47ca`,
  <https://huggingface.co/Qwen/Qwen3-0.6B/tree/c1899de289a04d12100db370d81485cdf75e47ca>,
  `tokenizer.json` SHA-256
  `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`
- Our immutable reports:
  [`locomo-retrieval-v2.json`](../reports/locomo-retrieval-v2.json) /
  [`locomo-retrieval-v2.md`](../reports/locomo-retrieval-v2.md) and
  [`locomo-retrieval-v1.json`](../reports/locomo-retrieval-v1.json) /
  [`locomo-retrieval-v1.md`](../reports/locomo-retrieval-v1.md)
