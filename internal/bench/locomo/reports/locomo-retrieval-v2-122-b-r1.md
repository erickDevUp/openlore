# OpenLore LoCoMo retrieval-only benchmark — v2 (complete-evidence rules)

- Generated (UTC): `2026-12-28T20:30:41Z`
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `99de4915fe62e580654e23f48c5d5b4cf0f512b8ba8d77f9f7bbdc2cda3384d0`
- Query mode: `frozen-json` (`internal/bench/locomo/testdata/locomo-v2-ab-queries-upstage-solar-mini-4-5-free.json`, sha256 `1ae68c1c3f999f5e537a19bd88bc82b7eda4e231604fea345f3a1b120289b328`, 1540 entries, model `kilo/upstage/solar-mini-4-5-free`, prompt sha256 `6b9809e43961bb858a540cdd1845ad105d2f22d1b41533dbd4e9ad44333bfb2a`, generated `2026-12-24T18:25:38Z`, fallbacks 0, note selected by fixed 30-question probe (conv-26:0..29, batch 30): kilo/upstage/solar-mini-4-5-free was the fastest successful concrete model (9.00s total, 30/30 valid, 0 failed attempts/retries), quality high (preserves names, dates/numbers, proper nouns and quoted phrase; no invented facts; max 5 words); beats the kilo/kilo-auto/free reference on retention (auto dropped 4 years and part of the quoted title); models that leaked counseling into conv-26:13 and slow/timeout models were rejected. All 1540 queries regenerated from scratch with the same PROMPT_TEMPLATE and protocol)
- Dataset: `locomo10` (snap-research/locomo @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`) sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`, 2805274 bytes
- Dataset URL: https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json
- Model: `ibm-granite/granite-embedding-97m-multilingual-r2` (hybrid configured via 'bank set-embedding --db <tmp> --bank default --model ibm-granite/granite-embedding-97m-multilingual-r2' on fresh DB)
- Model artifact: repo `ibm-granite/granite-embedding-97m-multilingual-r2` revision `d0638e6c9b1f30388df3fd3187951b547c422883` ONNX `onnx/model.onnx` precision `fp32` sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70` (390004608 bytes, 371.94 MiB), model disk 415321540 bytes (396.08 MiB), dims 384
- Resources: peak RSS 1522.47 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 2009.87 s (2.93 turns/s)
- Retrieval mode: `hybrid`; bank `top_k=10`, `memory_search` `limit=100`
- Tokenizer: `Qwen/Qwen3-0.6B` @ `c1899de289a04d12100db370d81485cdf75e47ca` (tokenizer.json sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, mode `exact`, special tokens=false, separator `newline`)
- Excluded categories: 5
- Counts: conversations=10, sessions=272, turns_ingested=5882, questions_total=1986, excluded_category_5=446, questions_considered=1540, questions_scored=1531, questions_excluded=9 (empty_evidence=4, unresolved_evidence=5), unresolved_evidence_tokens=5, unresolved_evidence_questions=5, ranking_questions_scored=1536
- Runtime: 2254.15 s
- Host: linux/amd64

## Complete-evidence rules

- Question set: 1,540 non-adversarial questions minus 4 with empty evidence minus 5 with unresolved turn IDs under strict raw evidence matching (split on ';' and whitespace, raw token compared to ingested dia_ids, no zero-pad canonicalization).
- Hit: returned text (whitespace-normalized) must contain every cited evidence turn in full; identical text can satisfy multiple citations; no LLM answerer or judge.
- Cutoffs: `five` = first 5 results; `short` = first 400 tokens; `long` = first 1200 tokens; one `memory_search` per question with `limit: 100`; returned text is the `content` field of each result in rank order.
- Token cutoffs join the returned results with newline separators and take the first N tokens of the joined text.

## Complete evidence — overall

| Cutoff | Hits | Questions | Percentage |
| --- | --- | --- | --- |
| five (first 5 results) | 495 | 1531 | 32.33% |
| short (first 400 tokens) | 665 | 1531 | 43.44% |
| long (first 1200 tokens) | 866 | 1531 | 56.56% |

## Complete evidence — by category

| Category | Name | Questions | five | short | long |
| --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 279 | 6 (2.15%) | 20 (7.17%) | 43 (15.41%) |
| 2 | temporal | 320 | 155 (48.44%) | 193 (60.31%) | 232 (72.50%) |
| 3 | open-domain | 92 | 11 (11.96%) | 11 (11.96%) | 19 (20.65%) |
| 4 | single-hop | 840 | 323 (38.45%) | 441 (52.50%) | 572 (68.10%) |

## Comparison with external published snapshot

External rows are the **published 2026-12-12 snapshot** from the [AgentMemory LoCoMo article](https://www.agent-memory.dev/research/locomo-retrieval) and [run record](https://www.agent-memory.dev/comparison-runs.json) (revision `b1bf403b4a255fe4e617e3639e28fa17106edd61`, run record sha256 `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`); they are **external figures, not re-run by this harness**. Cutoffs are the same: first 1200 tokens, first 400 tokens, first 5 results, out of 1531 questions. The OpenLore row is from this report.

| System | Source | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| OpenLore (this report) | this report (v2 rules) | 866 (56.56%) | 665 (43.44%) | 495 (32.33%) |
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
| 1536 | 0.1666 | 0.3014 | 0.4306 | 0.2793 | 0.3031 |

### By category

| Category | Name | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 282 | 0.0414 | 0.0903 | 0.1798 | 0.1767 | 0.1392 |
| 2 | temporal | 321 | 0.2604 | 0.4468 | 0.5833 | 0.3941 | 0.4294 |
| 3 | open-domain | 92 | 0.0743 | 0.1612 | 0.1655 | 0.1443 | 0.1343 |
| 4 | single-hop | 841 | 0.1829 | 0.3319 | 0.4853 | 0.2847 | 0.3283 |

## Latency (`memory_search`)

| Queries | Mean (ms) | p50 (ms) | p95 (ms) |
| --- | --- | --- | --- |
| 1536 | 125.040 | 92.923 | 281.472 |

### Ranking by conversation

| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 150 | 0.0833 | 0.2400 | 0.3944 | 0.1891 | 0.2351 |
| conv-30 | 81 | 0.2535 | 0.3708 | 0.4905 | 0.3596 | 0.3808 |
| conv-41 | 152 | 0.1579 | 0.2697 | 0.4169 | 0.2530 | 0.2795 |
| conv-42 | 199 | 0.1892 | 0.2945 | 0.4011 | 0.2856 | 0.2984 |
| conv-43 | 178 | 0.2505 | 0.4125 | 0.5228 | 0.3899 | 0.4017 |
| conv-44 | 123 | 0.1141 | 0.2811 | 0.4778 | 0.2563 | 0.2975 |
| conv-47 | 150 | 0.1750 | 0.3694 | 0.4917 | 0.3229 | 0.3453 |
| conv-48 | 191 | 0.1972 | 0.2980 | 0.4087 | 0.2954 | 0.3093 |
| conv-49 | 156 | 0.1498 | 0.2773 | 0.3811 | 0.2629 | 0.2790 |
| conv-50 | 156 | 0.0983 | 0.2158 | 0.3600 | 0.1889 | 0.2246 |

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
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- External comparison figures are the published 2026-12-12 snapshot (not re-run here); see the comparison article for the per-category reading.
- Dataset provenance, metric definitions, comparison article and caveats: [internal/bench/locomo/README.md](../README.md).
