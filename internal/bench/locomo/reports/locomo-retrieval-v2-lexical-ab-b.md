# OpenLore LoCoMo retrieval-only benchmark — v2 (complete-evidence rules)

> **Mode:** preliminary lexical-only run: no embedding model loaded; each fresh conversation bank cleared with `openlore bank set-embedding --db <tmp> --bank default --clear` before ingest/search; not the hybrid benchmark

- Generated (UTC): `2026-12-24T04:41:08Z`
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8`
- Query mode: `frozen-json` (`internal/bench/locomo/testdata/locomo-v2-ab-queries.json`, sha256 `092364f98d9ba03c349ced5f7f194f9668ef26aa2652f38c235d804fb22aeca5`, 1540 entries, model `kilo/kilo-auto/free`, prompt sha256 `6b9809e43961bb858a540cdd1845ad105d2f22d1b41533dbd4e9ad44333bfb2a`, generated `2026-12-24T02:44:44Z`, fallbacks 0, note gemma-4-31b-it:free was rate-limited upstream before generation; without a valid Kilo key the kilo/*:free gateway models failed auth; with the owner-provided Kilo key, kilo/kilo-auto/free passed the same 30-question probe batch in 13.16s (30/30 valid) vs 58.25s for openrouter/z-ai/glm-5.3:free, so all 1540 queries were regenerated from scratch with kilo/kilo-auto/free; the openrouter partial checkpoint (900 entries) was discarded)
- Dataset: `locomo10` (snap-research/locomo @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`) sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`, 2805274 bytes
- Dataset URL: https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json
- Model: `none (lexical-only; no embedding model loaded)` (lexical-only (fresh bank embedding config cleared via openlore bank set-embedding --clear before ingest))
- Retrieval mode: `lexical-only`; bank `top_k=10`, `memory_search` `limit=100`
- Tokenizer: `Qwen/Qwen3-0.6B` @ `c1899de289a04d12100db370d81485cdf75e47ca` (tokenizer.json sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, mode `exact`, special tokens=false, separator `newline`)
- Excluded categories: 5
- Counts: conversations=10, sessions=272, turns_ingested=5882, questions_total=1986, excluded_category_5=446, questions_considered=1540, questions_scored=1531, questions_excluded=9 (empty_evidence=4, unresolved_evidence=5), unresolved_evidence_tokens=5, unresolved_evidence_questions=5, ranking_questions_scored=1536
- Runtime: 21.30 s
- Host: linux/amd64

## Complete-evidence rules

- Question set: 1,540 non-adversarial questions minus 4 with empty evidence minus 5 with unresolved turn IDs under strict raw evidence matching (split on ';' and whitespace, raw token compared to ingested dia_ids, no zero-pad canonicalization).
- Hit: returned text (whitespace-normalized) must contain every cited evidence turn in full; identical text can satisfy multiple citations; no LLM answerer or judge.
- Cutoffs: `five` = first 5 results; `short` = first 400 tokens; `long` = first 1200 tokens; one `memory_search` per question with `limit: 100`; returned text is the `content` field of each result in rank order.
- Token cutoffs join the returned results with newline separators and take the first N tokens of the joined text.

## Complete evidence — overall

| Cutoff | Hits | Questions | Percentage |
| --- | --- | --- | --- |
| five (first 5 results) | 611 | 1531 | 39.91% |
| short (first 400 tokens) | 734 | 1531 | 47.94% |
| long (first 1200 tokens) | 827 | 1531 | 54.02% |

## Complete evidence — by category

| Category | Name | Questions | five | short | long |
| --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 279 | 12 (4.30%) | 25 (8.96%) | 39 (13.98%) |
| 2 | temporal | 320 | 180 (56.25%) | 200 (62.50%) | 218 (68.12%) |
| 3 | open-domain | 92 | 17 (18.48%) | 18 (19.57%) | 19 (20.65%) |
| 4 | single-hop | 840 | 402 (47.86%) | 491 (58.45%) | 551 (65.60%) |

## Comparison with external published snapshot

External rows are the **published 2026-12-12 snapshot** from the [AgentMemory LoCoMo article](https://www.agent-memory.dev/research/locomo-retrieval) and [run record](https://www.agent-memory.dev/comparison-runs.json) (revision `b1bf403b4a255fe4e617e3639e28fa17106edd61`, run record sha256 `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`); they are **external figures, not re-run by this harness**. Cutoffs are the same: first 1200 tokens, first 400 tokens, first 5 results, out of 1531 questions. The OpenLore row is from this report.

| System | Source | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| OpenLore (this report) | this report (v2 rules) | 827 (54.02%) | 734 (47.94%) | 611 (39.91%) |
| AgentMemory (hybrid) | external published snapshot | 1111 (72.57%) | 917 (59.90%) | 770 (50.29%) |
| Mem0 | external published snapshot | 1081 (70.61%) | 914 (59.70%) | 822 (53.69%) |
| LangGraph | external published snapshot | 1055 (68.91%) | 833 (54.41%) | 671 (43.83%) |
| Supermemory | external published snapshot | 1035 (67.60%) | 850 (55.52%) | 680 (44.42%) |
| Hindsight | external published snapshot | 952 (62.18%) | 555 (36.25%) | 350 (22.86%) |
| their `sqlite` baseline | external published snapshot | 939 (61.33%) | 768 (50.16%) | 655 (42.78%) |

## Ranking metrics (v1-compatible)

_v1-compatible ranking metrics: same 1,536 questions and canonical evidence resolution as v1, computed from the top 10 of the limit-100 memory_search response._

### Overall

| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| 1536 | 0.2339 | 0.3765 | 0.5073 | 0.3572 | 0.3783 |

### By category

| Category | Name | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 282 | 0.0507 | 0.1220 | 0.2428 | 0.2228 | 0.1803 |
| 2 | temporal | 321 | 0.3362 | 0.5086 | 0.6446 | 0.4696 | 0.4985 |
| 3 | open-domain | 92 | 0.0888 | 0.2092 | 0.2631 | 0.2067 | 0.1992 |
| 4 | single-hop | 841 | 0.2721 | 0.4296 | 0.5704 | 0.3759 | 0.4183 |

## Latency (`memory_search`)

| Queries | Mean (ms) | p50 (ms) | p95 (ms) |
| --- | --- | --- | --- |
| 1536 | 2.424 | 2.200 | 4.483 |

### Ranking by conversation

| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 150 | 0.2300 | 0.4033 | 0.5456 | 0.3566 | 0.3921 |
| conv-30 | 81 | 0.2905 | 0.4469 | 0.5560 | 0.4088 | 0.4325 |
| conv-41 | 152 | 0.2368 | 0.3871 | 0.5071 | 0.3622 | 0.3834 |
| conv-42 | 199 | 0.2311 | 0.3401 | 0.4791 | 0.3416 | 0.3569 |
| conv-43 | 178 | 0.2374 | 0.3965 | 0.5122 | 0.3745 | 0.3888 |
| conv-44 | 123 | 0.2016 | 0.3238 | 0.4617 | 0.3060 | 0.3288 |
| conv-47 | 150 | 0.2017 | 0.3733 | 0.5217 | 0.3413 | 0.3713 |
| conv-48 | 191 | 0.2192 | 0.3782 | 0.4691 | 0.3461 | 0.3589 |
| conv-49 | 156 | 0.2625 | 0.3764 | 0.5357 | 0.3939 | 0.4079 |
| conv-50 | 156 | 0.2505 | 0.3697 | 0.5166 | 0.3590 | 0.3869 |

## Excluded questions (empty evidence)

| Sample | Category | Question | Raw evidence | Reason |
| --- | --- | --- | --- | --- |
| conv-26 | 3 | Would Melanie be considered a member of the LGBTQ community? | [] | evidence is empty |
| conv-26 | 3 | Would Melanie be considered an ally to the transgender community? | [] | evidence is empty |
| conv-50 | 3 | Would Dave prefer working on a Dodge Charger or a Subaru Forester? | [] | evidence is empty |
| conv-50 | 3 | Based on the conversation, did Calvin and Dave have a meeting in Boston between August and November 2023? Answer in yes or no. | [] | evidence is empty |

## Unresolved evidence (strict raw token matching)

| Sample | Category | Question | Token | Reason |
| --- | --- | --- | --- | --- |
| conv-42 | 1 | What things has Nate reccomended to Joanna? | `D10:19` | not found in conversation turns |
| conv-42 | 4 | What is one of Joanna's favorite movies? | `D` | malformed token |
| conv-43 | 1 | What authors has Tim read books from? | `D:11:26` | malformed token |
| conv-47 | 1 | What happened to John's job situation in 2022? | `D4:36` | not found in conversation turns |
| conv-50 | 2 | When did Dave buy a vintage camera? | `D30:05` | not found in conversation turns |

## Notes

- Category 5 (adversarial) is excluded from scoring and never queried; this is retrieval-only (no LLM answerer or judge) and is not LoCoMo QA F1 or vendor "J".
- Complete-evidence hit: whitespace-normalized returned text must contain every cited evidence turn in full; identical text can satisfy multiple citations.
- Strict raw evidence matching: tokens are split on ';' and whitespace and compared verbatim to ingested `dia_id`s, with no zero-pad canonicalization (so `D30:05` is unresolved). Any unresolved token excludes the question from the 1,531-question set; 4 empty-evidence questions are also excluded (9 exclusions listed above).
- Ranking metrics keep the v1 definition (Recall@k, MRR, nDCG@10 over top 10) on the v1-compatible 1,536-question set using canonical resolution; returned items map to turns only through `memory_read` `tags.turn_id`.
- The 5 unresolved-evidence questions are still queried with `memory_search` for the ranking section; the 4 empty-evidence questions are never queried.
- Query source: frozen query-writer JSON; each `memory_search` uses the frozen keywords for that question instead of the raw question text. Evidence, ranking and cutoff rules are unchanged.
- Never changes or tunes retrieval behavior: no stemmer, stopword list, fusion or switch changes; no embedding model is loaded or called; each fresh per-conversation bank has its embedding config cleared with `openlore bank set-embedding --clear` before ingest and search. This is a preliminary lexical-only diagnostic, not the hybrid benchmark.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- External comparison figures are the published 2026-12-12 snapshot (not re-run here); see the comparison article for the per-category reading.
- Dataset provenance, metric definitions, comparison article and caveats: [internal/bench/locomo/README.md](../README.md).
