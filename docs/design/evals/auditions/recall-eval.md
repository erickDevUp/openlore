# recall-eval audition — OpenLore

- **Verdict:** pending (Phase 1 checkpoint; pre-registered rule committed before measured runs)
- **Date:** 2026-12-26
- **Branch / base:** `erickdevup/audit-recall-eval` based on `bf79f62` (origin/main)
- **Harness:** `internal/bench/recall-eval/` (adapter, CLI, tests, README)
- **Reports (immutable):** `internal/bench/recall-eval/reports/` (Phase 1 + probe; Phase 2 not run yet)
- **Decision rule status:** committed before the first measured OpenLore run (system B, broken build, C probe)

> **Caveats (read first):** the questions were written to test
> [funes](https://github.com/huggingface/funes), and funes was developed and
> tuned against them; funes 1.14.0 is a vendor-tuned, **non-blind** baseline and
> its scores are not a blind test (never claim "we beat funes"). The mandatory
> baseline reproduction is the deterministic published BM25 (and reranker), not
> funes. This audition's primary adaptation is **message-level** (one message
> per record), which is not 1:1 comparable with funes (chunks + exchange framing
> + reranker) but is comparable with the published single-message BM25 baseline.
> Chinese and Portuguese sets are secondary/diagnostic because BM25 official
> splits Han runs into character pairs while OpenLore FTS5 does not, and
> Portuguese morphology is a separate axis; the decision rule is decided on
> English (`funes-memory` + `sharegpt-en`).

## 1. Dataset provenance and pin

| Item | Value |
| --- | --- |
| Dataset | `huggingface/recall-eval` (Hugging Face dataset) |
| Commit | `d2ae06c020a1e5b2ee07534b4ddc4b15ca4838aa` |
| Published hits | `huggingface/recall-eval-hits` bucket revision `6b23ae37ecc075d8acb8c073` (README pool-30 run) |
| Licenses | Questions, session lists, code: Apache-2.0. `funes-memory/traces.parquet`: Apache-2.0 (`huggingface/funes-memory`). `sharegpt/traces-*.parquet`: Apache-2.0 (`shareAI/ShareGPT-Chinese-English-90k`). `swe-chat/traces.parquet`: ODC-BY 1.0 (`SALT-NLP/SWE-chat`), citation below. `woxQAQ/pi-web` and `thomasmustier/*-sessions`: MIT (read from the Hub at the revisions in the session lists). |
| Cache (ignored, never committed) | `$XDG_CACHE_HOME/openlore-bench/recall-eval/` (`$HOME/.cache/...` when unset) |

SWE-chat citation (required by ODC-BY):

```bibtex
@inproceedings{baumann2026swechat,
  title={SWE-chat: Real-World AI Coding Sessions in the Wild},
  author={Baumann, Joachim and Padmakumar, Vishakh and Li, Xiang and Yang, John and Yang, Diyi and Koyejo, Sanmi},
  booktitle={Third Conference on Language Modeling},
  year={2026},
  url={https://arxiv.org/pdf/2604.20779v2}
}
```

Pinned SHA-256 and byte sizes verified by the harness on every run
(`internal/bench/recall-eval/pins.json`):

| File | Bytes | SHA-256 |
| --- | ---: | --- |
| `score.py` | 8153 | `9077ffcbf2fab40915810cfade96a71cc334438923b411e2c69b53c954740092` |
| `baseline.py` | 17371 | `edc2bbe7973341c685d9681c557ef82c0a6cba888a0c6e764c304bb7ab012463` |
| `funes-memory/questions.jsonl` | 161365 | `d9e26fac2d93baafdbc4549d826dacc6b0c8d5dfcd9171f8d23fd6d66ed3901a` |
| `funes-memory/sessions.jsonl` | 20277 | `b7bd3a719929f1a75cbf1029961879f9a627cd1d338604107572f36636d57db7` |
| `funes-memory/traces.parquet` | 28747242 | `c5cebd1956f0cdc98c388fa0380fec6821b3b864439c0c829e8c57757134ec1d` |
| `sharegpt/questions-en.jsonl` | 51507 | `1885377ab219abcd808f9a275a3d79c5dab2ac2c550fb56a02c5c64c0bcd11b7` |
| `sharegpt/questions-zh.jsonl` | 73093 | `5c05c894efdc04d9e342be115b21adbe3df392fe7c20c36919bbd2ce91be06e3` |
| `sharegpt/sessions-en.jsonl` | 234000 | `11285b95622502382690e639b0818b3f51ffb742656f1418067d001b63435fab` |
| `sharegpt/sessions-zh.jsonl` | 234000 | `3af71d571ee7083ad4cebd84f0fb45729e0051cb09dc20f3bc3c4fd222993156` |
| `sharegpt/traces-en.parquet` | 3656897 | `412f788555e1fbf4c205d19760f9309d01b11af675efcfce742ea690e7f8e50c` |
| `sharegpt/traces-zh.parquet` | 4153727 | `bd137722413c564050e2659f2a9422eeae0707554e75bf9744a18c661e71903d` |
| `swe-chat/questions-pt.jsonl` | 32521 | `6eb558e44e2b2df707a026d8d56e78cb7248c1011572d727bfd33c84d57eabd8` |
| `swe-chat/questions-zh.jsonl` | 79948 | `e8cf1992f589d5d08b90b6f8a7996fac2fc39b614ee7dd4ed7c825f7ce185c89` |
| `swe-chat/sessions-pt.jsonl` | 21879 | `8341251befa5ab661c2972dcc47be44cab61c89a504ed3d247d29094a09ed8e7` |
| `swe-chat/sessions-zh.jsonl` | 93373 | `7b9677ea9eeac4ab967ce29094fb232a2687df0f08d6b9be69fd8b4a16a5286f` |
| `swe-chat/traces.parquet` | 85262235 | `f122e88b4f72ea3743c02c66b4ca5cee3c359d45b8f6461ca8fd4af4abf35668` |
| `thomasmustier-pi-sessions/questions.jsonl` | 65627 | `a0ec0f21dc01e9bd23d631823575898f7dfc5fa0b6f6ee0dc15b9f11a0e38029` |
| `thomasmustier-pi-sessions/sessions.jsonl` | 139322 | `563f3f1a7f7992bb9b2872bc54e43b231b93759c98453663a3c9bccd81e59c8e` |

External parquet files read from the Hub at the revisions named by the session
lists (all 17 pinned by `repo|revision|path` → SHA-256 in `pins.json`; verified on
every run): `woxQAQ/pi-web` (93,835,254 B, sha256
`6c7a5a1e535c1dcd5a5bb7d3ea0af592606e7b15d1ee5a69ee1a60851cc117aa`) and the 16
`thomasmustier/*-sessions` parquet files (769,676,544 B total; per-file hashes in
`pins.json`).

Published BM25 hits pinned per set (`bm25.jsonl`): funes-memory
`6c316878fccb1e170768fd46639d30269a702b2c0dff1014e00e50156eadbeb9`,
sharegpt-en `e15b9aa6f7b37f331885a4e91a336d930aa2e96cb40f7affbdecca52b6de1edf`,
sharegpt-zh `6c9152a723eb53cb355dcfaf56e4d6567f2886030d8900e380a5dbcbaaeea28c`,
swe-chat-zh `c1ce24f9de7d89bac9d67560324369b710a7a2596248adbfcde3fb9ec647c28a`,
swe-chat-pt `7340bec1aacda18426cc78ae148dc45b9d2858c78c22ecff244d5eb21629aa1f`,
thomasmustier-pi-sessions `a81eec36cfd9269f2107ea8726f2daf1055fd88410f98a977932cd25e68f4a64`.

## 2. Retrieval-only adaptation mapping (primary, message-level)

Surface: the Go store API (`sqlite.Store` `Remember` / `Search`, like
`internal/evals`), not MCP: avoids IPC overhead and preserves record metadata.

- **Record:** every message of every listed session = one memory record in a
  single shared bank (`kind=message`, one shared bank for the set). No exchange
  framing, no neighbor context, no chunking in this audition (those are
  123-P2 levers). Empty-text messages are skipped while preserving the original
  message index, exactly like `baseline.py`'s `if text`.
- **Content:** the message text verbatim = `baseline.py` `text_of(message)`
  (`reasoning_content`, `content`, and `tool_calls` function name/arguments
  joined by `"\n"`), the same field BM25 indexes.
- **Metadata tags:** `session_id`, `message` (0-based message index in the
  session's `messages`), `set`, `harness`.
- **Query:** `question` verbatim, once per question, in the set's language; no
  query-writer, no translation. `limit=8` (found@8), no session tag filter (the
  bank holds exactly the listed sessions).
- **Hit → message:** by record metadata tags (`session_id`, `message`); never by
  parsing text. 1 record = 1 message = 1 hit.
- **`chars`:** sum of Unicode character (rune) counts of the returned top-8
  message texts (`item.Content`), no JSON wrappers — same definition as the BM25
  baseline's "length of their text". `score.py` computes the median reply size;
  reports also give p50/p95 (p50 matches `statistics.median`, p95 nearest-rank)
  and tokens/query = `chars/4`.
- **Latency/resources:** reported latency is engine `store.Search` wall time per
  question (p50/p95 nearest-rank), tag metadata mapping excluded. Peak RSS
  (`VmHWM`), DB disk size, and real ingest t/s (messages/s) are reported
  separately.
- **Systems:** `B` lexical-only (bank with no embedding config), `C` hybrid
  granite fp32 (`ibm-granite/granite-embedding-97m-multilingual-r2`,
  `onnx/model.onnx`), `broken` retrieval-off build (D5). 2 repeats per system;
  determinism compares hits/ranks (never latencies). Cost US$0.

## 3. Pre-registered decision rule (committed before measured runs)

**MDE:** `funes-memory` n=240 → 1 question = 0.42 pp; MDE = 2 questions
(0.83 pp) in found@8 or MRR. `sharegpt-en` n=100 → 1 question = 1 pp; MDE = 2
questions (2 pp). Noise floor 0 with 2 identical repeats in hits/ranks.

**Validity gates (blocking):**

1. Published BM25 reproduced exactly in the deciding set(s) (via `score.py` over
   the pinned published BM25 hits; or local re-scoring of published hits).
2. OpenLore hits pass `score.py` without error (all questions, sessions within
   the list).
3. Broken build: found@8 ≤ 5% (or ≥ 50 pp below C) in the primary set.
4. 2 identical repeats, budget met, dataset pinned and outside the repo,
   `chars` formula documented.

**`enter` (all required):**

1. Gates 1–4.
2. C > B by ≥ MDE in found@8 or MRR in `funes-memory`.
3. C does not regress vs B by more than MDE in `sharegpt-en` (found@8/MRR).
4. Reply-size parity: median `chars` of C ≤ 1.25× median `chars` of B in
   `funes-memory` (top-8 message texts; report p50/p95).
5. Canonical row labelled `retrieval-only (adapted: message-level; declared sets
   funes-memory + sharegpt-en; prompt/query verbatim)` with the note "funes
   1.14.0 is vendor-tuned non-blind baseline; BM25/reranker are the
   reproduction".

**`gate-only`:** Phase 1 valid but (a) C could not run `funes-memory` because of
the budget (control only), or (b) C does not separate from B by MDE / fails
reply-size parity.

**`discard`:** BM25 reproduction fails, or the adapter does not validate, or the
cost makes Phase 1 infeasible.

**Budget (Phase 2, C hybrid):** first a probe on 200 messages of
`funes-memory` → msg/s and projected full-set ingest time. Caps: ≤ 45 min
ingest per repeat per set and 2 repeats (≤ 90 min/set). If the `funes-memory`
projection exceeds 45 min/repeat, do NOT run `funes-memory`; C runs only
`sharegpt-en` → verdict ceiling `gate-only` (record the projected t/s for the
future). Secondary/diagnostic sets (only if there is budget; never decide):
sharegpt-zh, swe-chat-zh, swe-chat-pt, thomasmustier-pi-sessions.

**Follow-up notes for the eval contract (not implemented here):** Missy's two
contract adjustments validated with this audition are (1) budget probe before
running the deciding system, and (2) vendor-tuned/non-blind baselines are
labelled and do not count as the mandatory published reproduction (the
deterministic BM25/reranker or published-hits re-scoring does).

## 4. Phase 1 results

_(to be filled after the Phase 1 run at checkpoint)_

## 5. Phase 2 probe (C hybrid granite fp32, 200 messages of funes-memory)

_(to be filled after the probe run at checkpoint)_

## 6. Phase 2 results (C hybrid)

_(not run at checkpoint; requires explicit continuation after the probe result
and Missy's set-selection confirmation)_

## 7. Reproduce

_(to be filled with exact commands and cache layout)_

## 8. Limitations and open questions

- **Non-blind vendor baseline:** the questions were written to test funes and
  funes was tuned against them; never present funes 1.14.0 as a blind baseline
  or claim "we beat funes".
- **Adaptation, not leaderboard protocol:** message-level records (no chunks,
  exchange framing, neighbors, or reranker) are comparable with the published
  single-message BM25 baseline, not 1:1 with funes (chunks + framing + reranker).
- **Secondary languages:** zh/pt sets are diagnostic only (Han bigram tokenizer
  difference in official BM25 vs OpenLore FTS5; Portuguese morphology).
- **Ingest cost:** the C hybrid ingest embeds one message per `Remember`; the
  200-message probe measures real msg/s and projects full-set ingest before
  Phase 2 runs.
- **No own leak/as_of/abstention gates:** recall-eval has no forbidden cases;
  the negative control is the broken retrieval-off build plus lexical-only
  ablation; own gates are covered by `evals@v3`.
- **Host contention:** measurements may run while other local jobs use CPU;
  latencies and ingest t/s are reported as observed and are not isolated.
