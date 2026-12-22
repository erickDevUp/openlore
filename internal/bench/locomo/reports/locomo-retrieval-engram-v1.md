# Engram LoCoMo retrieval-only benchmark — v1 (complete-evidence rules)

- Generated (UTC): `2026-12-22T22:10:27Z`
- Harness: `openlore-bench locomo-engram`
- External system: Engram `v3.8.0` (binary sha256 `2a267fc5ee47300998a3fc069477e6efa1f0cd080d318a3d6e6151fc5705a1fe`)
- Adapter mode: persistent local HTTP server (`engram serve <port>`); server command `engram serve <local-port>`
- Environment: `ENGRAM_DATA_DIR=<isolated temporary directory outside the repository; removed after run>`, `ENGRAM_NO_UPDATE_CHECK=1`
- Isolated data dir: isolated temporary ENGRAM_DATA_DIR outside the repository (under --work-dir); removed after run; live/default Engram data directory never opened (live/default DB touched=false)
- Observation mapping: title=`dia_id`, content=`turn text sent verbatim (text-only; blip_caption and img_url ignored; Engram trims boundary whitespace on save, see content_verification)`, type=`manual`, project=`conversation sample_id`, session=`locomo-<sample_id>`
- Ingest request: `POST /observations {session_id, title: dia_id, content: turn text as sent, type: manual, project: <sample_id>, scope: project}`
- Content verification: each saved observation read back with GET /observations/<id>; title, type and project exact; content matches turn text with no truncation except Engram v3.8.0 trims leading/trailing whitespace on save (209/5882 turns had boundary whitespace trimmed; internal whitespace preserved); 5882/5882 verified
- Search request: `GET /search?q=<url-encoded question>&project=<sample_id>&limit=100 (match_mode omitted -> Engram default)`
- Search limit: requested `100`, Engram effective max `20`, observed max returned `1` (Engram v3.8.0 hard-caps search results at 20 (MCP mem_search schema: 'Max results (default: 10, max: 20)'; CLI and HTTP clamp limit=100 to 20); scoring uses the returned items (up to 20), no tuning applied)
- Search match mode: all (Engram default; FTS5 AND; match_mode omitted)
- Embedding/semantic path: none: Engram v3.8.0 search is keyword FTS5 (SQLite observations_fts with trigram tokenizer); no embedding/semantic model configured or invoked
- Dataset: `locomo10` (snap-research/locomo @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`) sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`, 2805274 bytes
- Dataset URL: https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json
- Tokenizer: `Qwen/Qwen3-0.6B` @ `c1899de289a04d12100db370d81485cdf75e47ca` (tokenizer.json sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, mode `exact`, special tokens=false, separator `newline`)
- Excluded categories: 5
- Counts: conversations=10, sessions=272, turns_ingested=5882, questions_total=1986, excluded_category_5=446, questions_considered=1540, questions_scored=1531, questions_excluded=9 (empty_evidence=4, unresolved_evidence=5), unresolved_evidence_tokens=5, unresolved_evidence_questions=5, ranking_questions_scored=1536
- Runtime: 37.69 s
- Host: linux/amd64

## Complete-evidence rules

- Question set: 1,540 non-adversarial questions minus 4 with empty evidence minus 5 with unresolved turn IDs under strict raw evidence matching (split on ';' and whitespace, raw token compared to ingested dia_ids, no zero-pad canonicalization).
- Hit: returned text (whitespace-normalized) must contain every cited evidence turn in full; identical text can satisfy multiple citations; no LLM answerer or judge.
- Cutoffs: `five` = first 5 results; `short` = first 400 tokens; `long` = first 1200 tokens; one Engram search per question with `limit: 100` requested; returned text is the `content` field of each result in rank order (up to 20 results returned by Engram v3.8.0's hard cap).
- Token cutoffs join the returned results with newline separators and take the first N tokens of the joined text.

## Complete evidence — overall

| Cutoff | Hits | Questions | Percentage |
| --- | --- | --- | --- |
| five (first 5 results) | 0 | 1531 | 0.00% |
| short (first 400 tokens) | 0 | 1531 | 0.00% |
| long (first 1200 tokens) | 0 | 1531 | 0.00% |

## Complete evidence — by category

| Category | Name | Questions | five | short | long |
| --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 279 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| 2 | temporal | 320 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| 3 | open-domain | 92 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| 4 | single-hop | 840 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |

## Complete evidence — by conversation

| Sample | Questions | five | short | long |
| --- | --- | --- | --- | --- |
| conv-26 | 150 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-30 | 81 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-41 | 152 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-42 | 197 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-43 | 177 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-44 | 123 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-47 | 149 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-48 | 191 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-49 | 156 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| conv-50 | 155 | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |

## Comparison with OpenLore v2 and external published snapshot

OpenLore v2 row is from the committed [v2 report](locomo-retrieval-v2.json) (`internal/bench/locomo/reports/locomo-retrieval-v2.json`, sha256 `6a9409c4a91a87562ab7f42c88f1e0c34edb1a7663d94a1bd8609e4f67b4eac3`) on the same 1531 questions. External rows are the **published 2026-12-12 snapshot** from the [AgentMemory LoCoMo article](https://www.agent-memory.dev/research/locomo-retrieval) and [run record](https://www.agent-memory.dev/comparison-runs.json) (revision `b1bf403b4a255fe4e617e3639e28fa17106edd61`, run record sha256 `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`); they are **external figures, not re-run by this harness**. Presentation tables omit the AgentMemory hybrid row by owner request; the committed v2 report retains the full original snapshot including it. Cutoffs are the same: first 1200 tokens, first 400 tokens, first 5 results, out of 1531 questions.

| System | Source | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| Engram (this report) | this report (Engram adapter; limit 100 requested, max 20 served) | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| OpenLore (v2 committed report) | committed v2 report | 877 (57.28%) | 662 (43.24%) | 457 (29.85%) |
| Mem0 | external published snapshot | 1081 (70.61%) | 914 (59.70%) | 822 (53.69%) |
| LangGraph InMemoryStore | external published snapshot | 1055 (68.91%) | 833 (54.41%) | 671 (43.83%) |
| Supermemory | external published snapshot | 1035 (67.60%) | 850 (55.52%) | 680 (44.42%) |
| Hindsight | external published snapshot | 952 (62.18%) | 555 (36.25%) | 350 (22.86%) |
| SQLite FTS5 (keyword baseline) | external published snapshot | 939 (61.33%) | 768 (50.16%) | 655 (42.78%) |

### Comparison by category

| Category | System | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| multi-hop | Engram (this report) | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| multi-hop | OpenLore (v2 committed report) | 37 (13.26%) | 15 (5.38%) | 4 (1.43%) |
| multi-hop | Mem0 (external published snapshot) | 97 (34.77%) | 56 (20.07%) | 37 (13.26%) |
| multi-hop | LangGraph InMemoryStore (external published snapshot) | 93 (33.33%) | 51 (18.28%) | 29 (10.39%) |
| multi-hop | Supermemory (external published snapshot) | 94 (33.69%) | 54 (19.35%) | 29 (10.39%) |
| multi-hop | Hindsight (external published snapshot) | 67 (24.01%) | 19 (6.81%) | 8 (2.87%) |
| multi-hop | SQLite FTS5 (keyword baseline) (external published snapshot) | 57 (20.43%) | 22 (7.89%) | 14 (5.02%) |
| temporal | Engram (this report) | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| temporal | OpenLore (v2 committed report) | 218 (68.12%) | 173 (54.06%) | 121 (37.81%) |
| temporal | Mem0 (external published snapshot) | 262 (81.88%) | 234 (73.12%) | 221 (69.06%) |
| temporal | LangGraph InMemoryStore (external published snapshot) | 253 (79.06%) | 211 (65.94%) | 189 (59.06%) |
| temporal | Supermemory (external published snapshot) | 256 (80.00%) | 217 (67.81%) | 193 (60.31%) |
| temporal | Hindsight (external published snapshot) | 246 (76.88%) | 149 (46.56%) | 86 (26.88%) |
| temporal | SQLite FTS5 (keyword baseline) (external published snapshot) | 232 (72.50%) | 201 (62.81%) | 182 (56.88%) |
| open-domain | Engram (this report) | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| open-domain | OpenLore (v2 committed report) | 20 (21.74%) | 11 (11.96%) | 8 (8.70%) |
| open-domain | Mem0 (external published snapshot) | 40 (43.48%) | 23 (25.00%) | 21 (22.83%) |
| open-domain | LangGraph InMemoryStore (external published snapshot) | 42 (45.65%) | 27 (29.35%) | 19 (20.65%) |
| open-domain | Supermemory (external published snapshot) | 41 (44.57%) | 30 (32.61%) | 21 (22.83%) |
| open-domain | Hindsight (external published snapshot) | 31 (33.70%) | 18 (19.57%) | 12 (13.04%) |
| open-domain | SQLite FTS5 (keyword baseline) (external published snapshot) | 25 (27.17%) | 16 (17.39%) | 11 (11.96%) |
| single-hop | Engram (this report) | 0 (0.00%) | 0 (0.00%) | 0 (0.00%) |
| single-hop | OpenLore (v2 committed report) | 602 (71.67%) | 463 (55.12%) | 324 (38.57%) |
| single-hop | Mem0 (external published snapshot) | 682 (81.19%) | 601 (71.55%) | 543 (64.64%) |
| single-hop | LangGraph InMemoryStore (external published snapshot) | 667 (79.40%) | 544 (64.76%) | 434 (51.67%) |
| single-hop | Supermemory (external published snapshot) | 644 (76.67%) | 549 (65.36%) | 437 (52.02%) |
| single-hop | Hindsight (external published snapshot) | 608 (72.38%) | 369 (43.93%) | 244 (29.05%) |
| single-hop | SQLite FTS5 (keyword baseline) (external published snapshot) | 625 (74.40%) | 529 (62.98%) | 448 (53.33%) |

## Ranking metrics (v1-compatible)

_v1-compatible ranking metrics: same 1,536 questions and canonical evidence resolution as v1, computed from the top 10 of the search response; returned titles map to turns only when title equals an ingested dia_id (adapter stores dia_id as title)._

### Overall

| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| 1536 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |

### By category

| Category | Name | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 282 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| 2 | temporal | 321 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| 3 | open-domain | 92 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| 4 | single-hop | 841 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |

## Latency (Engram search HTTP GET)

| Queries | Mean (ms) | p50 (ms) | p95 (ms) |
| --- | --- | --- | --- |
| 1536 | 2.336 | 1.528 | 4.417 |

### Ranking by conversation

| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 150 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-30 | 81 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-41 | 152 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-42 | 199 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-43 | 178 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-44 | 123 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-47 | 150 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-48 | 191 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-49 | 156 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| conv-50 | 156 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 |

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

## Caveats

- Engram is an agent-memory store, not a raw turn bank; our adapter maps `title` = `dia_id`, `content` = turn text (text-only; `blip_caption` and `img_url` ignored), `type` = `manual`, project = conversation `sample_id`, one Engram session per conversation. That mapping is our adapter choice and may affect results.
- Engram v3.8.0 trims leading/trailing whitespace from observation content on save (209/5882 turns had boundary whitespace; all other bytes and internal whitespace were preserved with no truncation, verified by read-back). The complete-evidence hit rule whitespace-normalizes, so boundary trimming does not change hit evaluation.
- Single run; 10 conversations; retrieval-only (no LLM answerer or judge), so this is not LoCoMo QA F1 or vendor "J". Category 5 (adversarial) is excluded from scoring and never queried.
- Complete-evidence hit: whitespace-normalized returned text must contain every cited evidence turn in full; identical text can satisfy multiple citations.
- Strict raw evidence matching: tokens are split on ';' and whitespace and compared verbatim to ingested `dia_id`s, with no zero-pad canonicalization (so `D30:05` is unresolved). Any unresolved token excludes the question from the 1,531-question set; 4 empty-evidence questions are also excluded (9 exclusions listed above).
- Ranking metrics keep the v1 definition (Recall@k, MRR, nDCG@10 over top 10) on the v1-compatible 1,536-question set using canonical resolution; returned items map to turns only when the returned `title` equals an ingested `dia_id` (never by content). The 5 unresolved-evidence questions are still queried for ranking; the 4 empty-evidence questions are never queried.
- Effective Engram search limit: Engram v3.8.0 hard-caps search results at 20 (MCP mem_search schema: 'Max results (default: 10, max: 20)'; CLI and HTTP clamp limit=100 to 20); scoring uses the returned items (up to 20), no tuning applied. The returned text (and ranking) can contain at most 20 results, so the `short`/`long` token cutoffs are computed over at most 20 results; the request still uses `limit: 100` with no tuning.
- Search behaviour: all (Engram default; FTS5 AND; match_mode omitted); none: Engram v3.8.0 search is keyword FTS5 (SQLite observations_fts with trigram tokenizer); no embedding/semantic model configured or invoked.
- Engram's default FTS5 `all` matching requires every query token to match within the project, so natural-language questions can return zero results; this is Engram's default behaviour and was not tuned.
- Each Engram invocation used an isolated temporary `ENGRAM_DATA_DIR` under `--work-dir` (never the live/default Engram data directory or running processes), with `ENGRAM_NO_UPDATE_CHECK=1` and no cloud/network sync. The isolated data directory is removed after the run; the dataset (CC BY-NC) and tokenizer asset are never committed.
- Latency is Engram search HTTP GET wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- External comparison figures are the published 2026-12-12 snapshot (not re-run here); the committed v2 report retains the full original snapshot including the AgentMemory hybrid row, which is omitted from presentation tables here by owner request.
- Dataset provenance, metric definitions, comparison article and caveats: [internal/bench/locomo/README.md](../README.md).
