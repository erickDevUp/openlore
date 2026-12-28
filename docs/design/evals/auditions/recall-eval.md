# recall-eval audition — OpenLore

- **Verdict:** `gate-only` (no canonical table row). Phase 1 is valid on its
  covered scope: the pinned dataset verifies, published BM25 reproduces exactly
  on all 6 sets, local `baseline.py` BM25 is byte-identical on the deciding
  sets, the broken retrieval-off control is 0 on every set, and the two
  runnable B sets are deterministic. After the item 128 fix, the addendum (§9)
  re-ran B and broken on the four formerly blocked sets (B deterministic and
  `score.py` accepted; broken 0). Phase 2 cannot establish `enter`: C was not
  run because the isolated C granite-fp32 probe on `sharegpt-en` projected
  **326.26 min/repeat** (cap 45 min); the pre-registered rule and verdict are
  unchanged.
- **Date:** 2026-12-26 (isolated probe finished 2026-12-27T00:48:27Z UTC;
  addendum report `generated_at` 2026-12-27T01:11:18Z UTC)
- **Branch / base:** `erickdevup/recall-eval-addendum` based on `fda49b8`
  (origin/main, PR #13 merged; Phase 1 originally ran on
  `erickdevup/audit-recall-eval` based on `bf79f62`)
- **Engine commit (Phase 1 / probe):** `630d45fb126f813734892ec310c3e8f0fca1a41b` / `7b554f330fdfc8af3fde4265be9d1e6760d8a1cf`
- **Harness:** `internal/bench/recall-eval/` (adapter, CLI, tests, README); binary SHA-256 (Phase 1 / addendum): `aaf3427bb6d4b915cae75b98eea4742ee058ae16bd60e63c0c26cb3ff3e50074` / `b31680ffadb7dfb08d0e8f287aca16279fd30160d855c3ce12accb75dc07e412`
- **Broken binary (scratch, never committed):** SHA-256 (Phase 1 / addendum): `f9105ac30b338ae2988705ad36d3f0f1f5ec8bd5fa5a94d5f605ae18d9f869fe` / `cd89c0a6fa92bb0b0ae54ec88c24924d30c6d62f753904d06a71fb40c2cbc746`
- **Reports (immutable):** `internal/bench/recall-eval/reports/recall-eval-phase1.{json,md}` (16 runs, 4 blocked sets), `recall-eval-probe.{json,md}`, `recall-eval-addendum.{json,md}` (16 runs; §9); `recall-eval-phase1-blocked.md` is the kept interim checkpoint note (superseded by this document)
- **Decision rule status:** committed before the first measured OpenLore run (system B, broken build, C probe)
- **Cost:** US$0 (local, retrieval-only, no paid APIs)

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

All 47 pinned files were SHA-256 verified by the harness on each
`verify`/`phase1`/`probe` run (`internal/bench/recall-eval/pins.json`).
Pinned dataset files:

| File | Bytes | SHA-256 |
| --- | ---: | --- |
| `score.py` | 6443 | `9077ffcbf2fab40915810cfade96a71cc334438923b411e2c69b53c954740092` |
| `baseline.py` | 14748 | `edc2bbe7973341c685d9681c557ef82c0a6cba888a0c6e764c304bb7ab012463` |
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
- **Scratch DB:** fresh temp SQLite DB per set/repeat; engine `Open` pragmas
  (WAL, foreign_keys, busy_timeout) plus one connection and
  `PRAGMA synchronous=OFF` (scratch durability disabled; retrieval behavior
  unchanged).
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

Run command (harness binary SHA-256
`aaf3427bb6d4b915cae75b98eea4742ee058ae16bd60e63c0c26cb3ff3e50074`, engine
commit `630d45fb126f813734892ec310c3e8f0fca1a41b`, generated
`2026-12-26T18:36:26Z`):

```sh
/tmp/opencode/recall-eval/bin/recall-eval phase1 --repeats 2 \
  --broken-binary /tmp/opencode/recall-eval-broken/bin/recall-eval \
  --broken-commit bf79f6207be0841e5b1edb0b69e0416b8fa08a67 \
  --broken-patch-note "temporary retrieval-off patch in internal/infra/sqlite/memory_service.go (Search and SearchLexical return empty results), scratch copy of base bf79f62; never committed" \
  --baseline-python /tmp/opencode/recall-eval/venv/bin/python \
  --blocked-b-sets funes-memory,swe-chat-pt,swe-chat-zh,thomasmustier-pi-sessions \
  --blocked-reason "Store.Search fails when a query matches >32766 memories (SQLite variable limit); recorded blocked for B/C in this audition (engine bug item 128); not a benchmark verdict" \
  --blocked-evidence "memory_service.go:802 collects every matched memory id with no LIMIT; :905/:926 builds one ? placeholder per id; modernc SQLite MAX_VARIABLE_NUMBER=32766; observed on funes-memory q011: 33,398 matches of 38,703 messages, error: sqlite: get sources for memories: SQL logic error: too many SQL variables (1)" \
  --hits-dir /tmp/opencode/openlore-bench/recall-eval/work/hits/phase1 \
  --out-dir internal/bench/recall-eval/reports --name recall-eval-phase1
```

### 4.1 Published BM25 reproduction and local baseline

All 47 pinned files verified; `score.py` over the pinned published hits matched
the README table exactly on all 6 sets (`published_bm25_all_match: true`):

| Set | hit@1 | hit@5 | found@8 | MRR | q | reply median chars |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| funes-memory | 42 | 89 | 112 | 0.261 | 240 | 16317 |
| sharegpt-en | 23 | 90 | 94 | 0.513 | 100 | 7904 |
| sharegpt-zh | 13 | 79 | 85 | 0.403 | 100 | 3680 |
| swe-chat-zh | 11 | 52 | 67 | 0.299 | 100 | 4314 |
| swe-chat-pt | 10 | 23 | 28 | 0.444 | 36 | 20900 |
| thomasmustier-pi-sessions | 27 | 51 | 58 | 0.369 | 100 | 17254 |

Local `baseline.py --sets funes-memory sharegpt-en --rerankers` (empty
rerankers, `--out` scratch) scored identically and produced hits files
**byte-identical** to the published BM25 hits:

- funes-memory: sha256 `6c316878fccb1e170768fd46639d30269a702b2c0dff1014e00e50156eadbeb9`
  (42/89/112/0.261/16317; match true)
- sharegpt-en: sha256 `e15b9aa6f7b37f331885a4e91a336d930aa2e96cb40f7affbdecca52b6de1edf`
  (23/90/94/0.513/7904; match true)

### 4.2 Runnable systems and broken negative control

`B` (lexical-only) ran on the two English sharegpt sets that do not hit the
engine variable-limit path; `broken` (retrieval-off) ran on all 6 sets. Every
run passed `score.py` (`score_py_ok: true`) and 2 repeats produced identical
hits (`determinism.hits_equal: true` for all 8 system/set pairs; found@8/MRR
range 0).

| System | Set | q | hit@1 | hit@5 | found@8 | MRR | score.py reply median chars |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| B | sharegpt-en | 100 | 24 | 89 | 93 | 0.511 | 8056 |
| B | sharegpt-zh | 100 | 10 | 22 | 28 | 0.154 | 2178 |
| broken | funes-memory | 240 | 0 | 0 | 0 | 0.000 | 0 |
| broken | sharegpt-en | 100 | 0 | 0 | 0 | 0.000 | 0 |
| broken | sharegpt-zh | 100 | 0 | 0 | 0 | 0.000 | 0 |
| broken | swe-chat-zh | 100 | 0 | 0 | 0 | 0.000 | 0 |
| broken | swe-chat-pt | 36 | 0 | 0 | 0 | 0.000 | 0 |
| broken | thomasmustier-pi-sessions | 100 | 0 | 0 | 0 | 0.000 | 0 |

Broken control satisfies gate 3 (`found@8 = 0 ≤ 5%`, `MRR = 0.000`) on every
set, including the 4 sets that were blocked for B/C in Phase 1 and were rerun
for B/broken in the addendum (§9).

### 4.3 Phase 1 blocked sets: `Store.Search` SQLite variable limit (engine bug item 128)

In Phase 1, four sets were recorded **blocked for B/C** (not a benchmark
verdict; the broken control still ran on them; the addendum §9 later ran B and
broken on the same four sets after the item 128 fix):

| Set | Non-empty messages | Phase 1 B/C status | Evidence |
| --- | ---: | --- | --- |
| funes-memory | 38,703 | blocked | observed `q011` error; 33,398/38,703 matches |
| swe-chat-zh | 103,760 | blocked | same shared lexical path; messages > 32,766 |
| swe-chat-pt | 38,476 | blocked | same shared lexical path; messages > 32,766 |
| thomasmustier-pi-sessions | 161,048 | blocked | same shared lexical path; messages > 32,766 |

On `funes-memory` (38,703 messages), `B` failed in `q011`:

```text
recall-eval: search question q011: sqlite: get sources for memories: SQL logic error: too many SQL variables (1)
```

Root cause in the engine at the audition base: `Store.Search` →
`lexicalCandidates` → `searchMemoryItems`
(`internal/infra/sqlite/memory_service.go:802`) collects **every** matching
memory id without a SQL `LIMIT`; `sourcesByMemoryIDs` then builds one `?`
placeholder per matched id (`memory_service.go:905`, error at `:926`). `q011`
matches 33,398 of 38,703 messages, exceeding modernc SQLite's
`MAX_VARIABLE_NUMBER=32766`. System C uses the same lexical branch first, so it
is affected by construction; any set where a query matches >32766 memories is
vulnerable. Per Missy's decision, the Phase 1 run did not change engine code,
mapping, or the pre-registered rule; the four sets were recorded blocked for
B/C in Phase 1. The bug is tracked as OpenLore item 128; it was later fixed in
PR #10 / main commit `8a592e4`. This addendum branch is based on `fda49b8`,
which includes that fix, and §9 uses it to run B and the broken control on
these four sets; C remains unrun. Gate 2 (`OpenLore hits pass score.py without
error`) was not satisfied on the blocked sets in Phase 1; they were recorded
blocked, not passed (B reruns in §9 pass `score.py` on all four sets).

### 4.4 Runtime, resources, disk, and cost (Phase 1)

Per-run observed values from `recall-eval-phase1.json` (2 repeats each;
scratch SQLite DB, `GOMAXPROCS=2`, shared host):

| System | Set | Repeat | Ingest s | msg/s | Search p50/p95 ms | Peak RSS MiB | DB MiB |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| B | sharegpt-en | 1 | 9.89 | 681.5 | 168.46 / 240.42 | 67.4 | 35.26 |
| B | sharegpt-en | 2 | 9.76 | 690.4 | 187.28 / 325.74 | 68.2 | 34.49 |
| B | sharegpt-zh | 1 | 9.33 | 722.0 | 3.62 / 24.09 | 68.2 | 35.08 |
| B | sharegpt-zh | 2 | 9.37 | 719.3 | 3.27 / 28.88 | 68.2 | 35.10 |
| broken | funes-memory | 1 | 63.43 | 610.2 | 0.02 / 0.03 | 155.7 | 225.59 |
| broken | funes-memory | 2 | 63.31 | 611.3 | 0.02 / 0.03 | 156.9 | 224.95 |
| broken | sharegpt-en | 1 | 9.95 | 677.1 | 0.02 / 0.03 | 48.8 | 35.37 |
| broken | sharegpt-en | 2 | 9.30 | 724.7 | 0.02 / 0.03 | 48.9 | 35.08 |
| broken | sharegpt-zh | 1 | 9.54 | 706.0 | 0.02 / 0.03 | 47.0 | 34.62 |
| broken | sharegpt-zh | 2 | 9.57 | 704.1 | 0.02 / 0.03 | 47.9 | 35.33 |
| broken | swe-chat-zh | 1 | 211.59 | 490.4 | 0.02 / 0.03 | 326.5 | 563.13 |
| broken | swe-chat-zh | 2 | 239.89 | 432.5 | 0.02 / 0.11 | 310.5 | 562.27 |
| broken | swe-chat-pt | 1 | 77.69 | 495.2 | 0.03 / 0.15 | 144.4 | 221.57 |
| broken | swe-chat-pt | 2 | 77.20 | 498.4 | 0.02 / 0.09 | 152.3 | 222.49 |
| broken | thomasmustier-pi-sessions | 1 | 534.59 | 301.3 | 0.03 / 0.04 | 704.9 | 1148.09 |
| broken | thomasmustier-pi-sessions | 2 | 614.80 | 262.0 | 0.03 / 0.12 | 745.8 | 1149.31 |

B reply-size stats (`chars`, top-8 message texts, identical across repeats):
sharegpt-en p50 8056.5, p95 12967, mean 8503.29; tokens/query p50 2014.13,
p95 3241.75. sharegpt-zh p50 2178.5, p95 8243, mean 2873.23; tokens/query p50
544.63, p95 2060.75. Broken replies are 0 chars (retrieval off). Cost: **US$0**
(local, retrieval-only, no paid APIs); no data or model files were committed.

## 5. Phase 2 C-hybrid probe (isolated, granite fp32) and C decision

Probe report: `internal/bench/recall-eval/reports/recall-eval-probe.{json,md}`
(generated `2026-12-27T00:48:27Z`, engine commit
`7b554f330fdfc8af3fde4265be9d1e6760d8a1cf`).

### 5.1 Isolation check

Host isolation was checked in a bounded wait before launch: every 30 s the
checker inspected `ps` for heavy benchmark/engine jobs (`openlore-evals`,
`memoryagentbench`, `locomoconv`, `openlore-bench`, `locomo`, `longmemeval`,
`openlore mcp`/broken binaries, prior `recall-eval` runs) and `/proc/loadavg`.
Quiet was recorded at `2026-12-27T00:38:30Z`, load1 `3.63`, no heavy
benchmark/engine processes; the probe ran foreground with `GOMAXPROCS=2`
from `2026-12-27T00:38:38Z` (uptime load1 `3.42`) to `2026-12-27T00:48:27Z`
(isolation log in scratch `/tmp/opencode/recall-eval/isolation-wait.log`,
never committed). The host is shared; the report notes load average
`4.87 7.32 7.50` at probe invocation, so CPU contention remains a caveat.

### 5.2 Probe command and result

Per the continuation decision, the fixed-sample probe was run on
`sharegpt-en` (the remaining English deciding set; in Phase 1 `funes-memory`
B/C was blocked by item 128; §9 later unblocked B/broken there, C still not
run). Method: 200 non-empty messages sampled with a
deterministic uniform stride in session-list/message-index order
(`index_i = floor(i*6738/200)`), each ingested through the adapter's
`Remember` path into a fresh hybrid bank with granite fp32, one per-message
embedding; scratch DB `synchronous=OFF`.

```sh
/tmp/opencode/recall-eval/bin/recall-eval probe \
  --model ibm-granite/granite-embedding-97m-multilingual-r2 \
  --model-cache /tmp/opencode/openlore-models \
  --set sharegpt-en --probe-messages 200 \
  --cap-minutes 45 --max-wall-minutes 15 \
  --out-dir internal/bench/recall-eval/reports --name recall-eval-probe
```

Observed (model `ibm-granite/granite-embedding-97m-multilingual-r2`, dim 384,
ONNX `onnx/model.onnx`, 390,004,608 B, sha256
`68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`):

- Sample completed: **200/200** messages (`completed: true`).
- Model load: **1.61 s**; setup: **0.03 s**.
- Ingest: **581.05 s** for 200 messages = **0.34 msg/s** (0.3442).
- Per-message latency: mean **2905.23 ms**, p50 **1874.00 ms**, p95
  **8833.88 ms**, worst **20595.94 ms** (worst message 2043 chars, sample index
  39; nearest-rank p50/p95).
- Peak RSS: **1,262,673,920 B (~1204.2 MiB)**; scratch DB: **5,783,752 B
  (~5.52 MiB)**.
- Projected full-set ingest per repeat at observed rate:
  - `sharegpt-en` (6,738 messages): **19,575.5 s = 326.26 min/repeat**
  - `funes-memory` (38,703 messages): **112,441.3 s = 1874.02 min/repeat**
- Cap: **45 min/repeat**; `exceeds_cap: true`.

The probe log showed one GoMLX dynamic-execution fallback at start:

```text
GoMLX: dynamic execution failed for model "main_graph"; retrying with concrete input shapes: ... axis #1 is dynamic for one operand, and the other is not 1 for BinaryOp (Add) ...
```

The `sharegpt-en` projection is **326.26 min/repeat**, far above the 45-min cap
(7.25× the cap per repeat, 2×326.26 ≈ 652.5 min (~653) for 2 repeats at
constant rate). Under the
pre-registered budget rule, system C was **not run** on `sharegpt-en` (and not
on `funes-memory`), so there are **no Phase 2 C results**. The earlier
exploratory 200-message funes probe (killed at 7/200 after ~10m28s under
contention, ~<0.012 msg/s) is superseded by this completed isolated probe and
is not an official report.

### 5.3 Verdict: `gate-only` (no canonical table row)

Phase 1 validity gates pass on the covered scope: pin verification, published
BM25 exact reproduction on all 6 sets, byte-identical local `baseline.py` BM25
on the deciding sets, `score.py` acceptance of B runs, broken negative control
0 on every set, 2 identical repeats, dataset outside the repo, `chars` formula
documented, cost US$0. However the pre-registered `enter` rule requires C > B
by ≥ MDE on `funes-memory` plus no regression on `sharegpt-en` and reply-size
parity; C was not run because the isolated probe projects 326.26 min/repeat on
`sharegpt-en` (>45 min cap). In Phase 1, `funes-memory` B/C was also blocked by
engine bug item 128; the addendum (§9) later ran B and broken on
`funes-memory` (and the other three sets) after the fix in base `fda49b8`, but
C remains unrun because of the budget/throughput cap. Therefore the audition
closes **`gate-only`**, not `enter` (no C vs B separation) and not `discard`
(Phase 1 reproduction and validity passed at US$0). No canonical table row is
created; the ceiling from the budget rule is `gate-only`. A future audition
can retry C with a throughput improvement or larger budget (the engine
SQL-variable fix is already in main `8a592e4` and base `fda49b8`).

## 6. Reproduce

Cache root (ignored, never committed):
`CACHE=$XDG_CACHE_HOME/openlore-bench/recall-eval`; under it:
`repo/` (clone at `d2ae06c0…`), `parquet/huggingface__recall-eval/…` and
`parquet/<external repo with / -> __>/…`, `published-hits/6b23ae37…/<set>/`,
`extracted/<set>.jsonl`, `work/` (scratch DBs, hits, local baseline).
External parquet files are pinned by `repo|revision|path` in `pins.json`.
`extract_parquet.py` (pyarrow via a uv venv) converts pinned parquet traces to
normalized message JSONL using `baseline.py`'s `text_of` semantics; the Go
adapter reads only JSONL with the standard library.

```sh
export PATH="$HOME/.local/go/bin:$PATH"
export CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off
export XDG_CACHE_HOME=/tmp/opencode TMPDIR=/tmp/opencode
export OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models
go build -o /tmp/opencode/recall-eval/bin/recall-eval ./internal/bench/recall-eval/cmd
/tmp/opencode/recall-eval/bin/recall-eval verify
/tmp/opencode/recall-eval/bin/recall-eval extract --python /tmp/opencode/recall-eval/venv/bin/python
```

Published BM25 reproduction (all 6 sets): `score.py` over the pinned published
hits and over local `baseline.py --sets funes-memory sharegpt-en --rerankers`
(materialized symlinks in `$CACHE/materialized`); both match the table in §4.1.
Plain scorer command:

```sh
python3 "$CACHE/repo/score.py" "$CACHE/repo/funes-memory/questions.jsonl" \
  "$CACHE/published-hits/6b23ae37ecc075d8acb8c073/funes-memory/bm25.jsonl"
```

Phase 1 (16 completed runs; 4 sets recorded blocked for B/C in Phase 1 and
later rerun for B/broken in §9; completed runs are checkpointed under
`<work-dir>/phase1` and resumed on retry):

```sh
/tmp/opencode/recall-eval/bin/recall-eval phase1 --repeats 2 \
  --broken-binary /tmp/opencode/recall-eval-broken/bin/recall-eval \
  --broken-commit bf79f6207be0841e5b1edb0b69e0416b8fa08a67 \
  --broken-patch-note "temporary retrieval-off patch in internal/infra/sqlite/memory_service.go (Search and SearchLexical return empty results), scratch copy of base bf79f62; never committed" \
  --baseline-python /tmp/opencode/recall-eval/venv/bin/python \
  --blocked-b-sets funes-memory,swe-chat-pt,swe-chat-zh,thomasmustier-pi-sessions \
  --blocked-reason "Store.Search fails when a query matches >32766 memories (SQLite variable limit); recorded blocked for B/C in this audition (engine bug item 128); not a benchmark verdict" \
  --blocked-evidence "memory_service.go:802 collects every matched memory id with no LIMIT; :905/:926 builds one ? placeholder per id; modernc SQLite MAX_VARIABLE_NUMBER=32766; observed on funes-memory q011: 33,398 matches of 38,703 messages, error: sqlite: get sources for memories: SQL logic error: too many SQL variables (1)" \
  --hits-dir /tmp/opencode/openlore-bench/recall-eval/work/hits/phase1 \
  --out-dir internal/bench/recall-eval/reports --name recall-eval-phase1
```

Broken build (negative control, scratch only, never committed): copy the
worktree (including this package) excluding `.git/.atl/dist`, patch
`internal/infra/sqlite/memory_service.go` by inserting `return empty, nil`
after limit validation in `SearchLexical` and `Search`, then
`go build -o /tmp/opencode/recall-eval-broken/bin/recall-eval ./internal/bench/recall-eval/cmd`.
Built binary SHA-256:
`f9105ac30b338ae2988705ad36d3f0f1f5ec8bd5fa5a94d5f605ae18d9f869fe`.
Patch diff (never committed):

```diff
@@ -284,6 +284,8 @@
  		limit = *input.Limit
  	}
+ 	// BREAK (temporary recall-eval audition patch): retrieval off.
+ 	return empty, nil
  	keys := make([]string, 0, len(input.Tags))
@@ -467,6 +469,8 @@
  		limit = *input.Limit
  	}
+ 	// BREAK (temporary recall-eval audition patch): retrieval off.
+ 	return empty, nil
  	keys := make([]string, 0, len(input.Tags))
```

Probe (run on quiet host; completed 200/200):

```sh
/tmp/opencode/recall-eval/bin/recall-eval probe \
  --model ibm-granite/granite-embedding-97m-multilingual-r2 \
  --model-cache /tmp/opencode/openlore-models \
  --set sharegpt-en --probe-messages 200 \
  --cap-minutes 45 --max-wall-minutes 15 \
  --out-dir internal/bench/recall-eval/reports --name recall-eval-probe
```

Single system/set run (used by the broken subprocess and future Phase 2):

```sh
/tmp/opencode/recall-eval/bin/recall-eval run --system B --set sharegpt-en \
  --repeat 1 --hits /tmp/hits.jsonl --work-dir /tmp/work
python3 "$CACHE/repo/score.py" "$CACHE/repo/sharegpt/questions-en.jsonl" /tmp/hits.jsonl
```

## 7. Limitations and open questions

- **Non-blind vendor baseline:** the questions were written to test funes and
  funes was tuned against them; funes 1.14.0 is vendor-tuned and non-blind.
  Never present it as a blind baseline or claim "we beat funes". The mandatory
  reproduction is deterministic published BM25 (and local `baseline.py`).
- **Adaptation, not leaderboard protocol:** message-level records (no chunks,
  exchange framing, neighbors, or reranker) are comparable with the published
  single-message BM25 baseline, not 1:1 with funes (chunks + framing + reranker).
- **Blocked primary set (Phase 1) / addendum:** in Phase 1, `funes-memory`
  (plus `swe-chat-zh`, `swe-chat-pt`, `thomasmustier-pi-sessions`) could not
  run B/C because of engine bug item 128. The addendum (§9) ran B and the
  broken control on all four sets after the fix in main `8a592e4`/base
  `fda49b8`; C is still not run. The blocked entries in the Phase 1 report
  remain recorded as historical blocked status.
- **Secondary languages:** zh/pt sets are diagnostic only (Han bigram tokenizer
  difference in official BM25 vs OpenLore FTS5; Portuguese morphology).
- **Ingest cost / throughput:** the C hybrid path embeds one message per
  `Remember`; the isolated probe measured 0.34 msg/s and projected 326.26
  min/repeat for `sharegpt-en` (1874.02 min/repeat for `funes-memory`), which
  exceeds the 45-min/repeat budget. One GoMLX dynamic-shape fallback was
  observed at embedder start; long messages also raise per-message latency
  (worst 20.6 s for 2043 chars). C was not run.
- **Shared host:** measurements were taken under `GOMAXPROCS=2` with a bounded
  isolation check; other local jobs can still affect latency and ingest t/s.
  Report observed values rather than isolated guarantees.
- **No own leak/as_of/abstention gates:** recall-eval has no forbidden cases;
  the negative control is the broken retrieval-off build plus the B
  lexical-only ablation; own gates are covered by `evals@v3`.
- **No canonical row:** verdict is `gate-only`; canonical table remains
  untouched.

## 8. Contract legend, shared-bank semantics, and gates (pre-merge addendum)

Both committed reports (`recall-eval-phase1.{json,md}` and
`recall-eval-probe.{json,md}`) carry the fixed contract `legend` and `gates`
objects/lines required by `docs/design/evals/contract.md`.

- **Fixed legend (reports):** protocol `retrieval-only (adapted: message-level;
  declared sets funes-memory + sharegpt-en)`.
  - **Embedder:** C/probe `ibm-granite/granite-embedding-97m-multilingual-r2`
    fp32 `onnx/model.onnx` (dim 384, sha256
    `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`);
    lexical-only B and broken retrieval-off declare no embedding model loaded.
  - **Tokens/query:** `chars/4` from the sum of returned top-8 message text
    runes (no JSON wrappers), reported mean / p50 / p95.
  - **Shared-bank semantics:** one local shared bank for all agents: no
    per-agent ACLs, keys or private scopes; isolation is enforced at bank level
    (separate/forbidden bank) and by record tags `agent`/`session`/`project`;
    every agent may read and write everything in the shared bank. This
    adaptation uses one fresh shared bank per set/repeat/probe with record tags
    `session_id`/`message`/`set`/`harness` (declared in the mapping).
- **Gates (explicit N/A with reasons in every report):**
  - `leaks=n/a`: single shared bank, no forbidden-bank cases in this
    adaptation; no per-agent ACLs/keys/private scopes; `leaks=0` is not
    measured by a cross-bank test.
  - `abstention=n/a`: all queries are ranked retrieval; there are no
    `expect_empty`/abstention cases in recall-eval.
  - `as_of=n/a`: no temporal-validity/`as_of` cases in recall-eval; the adapter
    never passes `as_of`.
  - `lineage=n/a`: no supersession chains or derived/superseded memories in
    recall-eval; every record is a plain `kind=message` memory.
- **Pre-merge legend/gates regeneration (2026-12-26, after commit `f79768c`).**
  The committed Phase 1 and probe reports were re-rendered from their measured
  JSON through the generator to add the `legend` and `gates` fields/lines
  (reports were still pre-merge, not merged). Verified against the
  pre-regeneration copies: JSON is deep-equal apart from `legend` and `gates`;
  Markdown diff only adds the `Legend` and `Gates` lines; numbers, pins,
  `generated_at`, model/binary SHAs, blocked sets and verdict are unchanged
  (no harness re-run).
- **Pre-registration check:** the `## 3. Pre-registered decision rule` block
  content is unchanged from pre-run commit `8cc4592` (`git diff 8cc4592..HEAD`
  on that block is empty); post-run results and this addendum stay outside it.

## 9. Addendum (blocked sets unblocked after item 128)

### 9.1 Motivation and run identity

Phase 1 recorded `funes-memory`, `swe-chat-zh`, `swe-chat-pt` and
`thomasmustier-pi-sessions` as **blocked for B/C** because `Store.Search`
failed with the SQLite variable-limit bug (item 128; see §4.3). Item 128 was
fixed in main `8a592e4`; this addendum branch is based on main `fda49b8`,
which includes the fix. The optional addendum was requested to measure B
(lexical-only) and the broken negative control on the four sets; **C was not
run** and the pre-registered rule and verdict are unchanged.

- **Report (new, immutable):**
  `internal/bench/recall-eval/reports/recall-eval-addendum.{json,md}`
  (`generated_at` `2026-12-27T01:11:18Z` UTC; 16 runs).
- **Branch / base:** `erickdevup/recall-eval-addendum` / `fda49b8457646dcc23f746f38ee811bee1cce183`.
- **Harness support commit:** `df19c95b5e9d9de572d0cd1c730b966db012e160`; harness
  binary SHA-256 `b31680ffadb7dfb08d0e8f287aca16279fd30160d855c3ce12accb75dc07e412`.
- **Broken build:** scratch copy of base `fda49b8` with the same temporary
  retrieval-off patch in `internal/infra/sqlite/memory_service.go` (`Search`
  and `SearchLexical` return empty; patch never committed); binary SHA-256
  `cd89c0a6fa92bb0b0ae54ec88c24924d30c6d62f753904d06a71fb40c2cbc746`.
- **Dataset / pins:** same pin `huggingface/recall-eval` @
  `d2ae06c020a1e5b2ee07534b4ddc4b15ca4838aa` and published hits @
  `6b23ae37ecc075d8acb8c073`; all 47 pinned files verified.
- **Mapping / environment:** same message-level mapping, `limit=8`,
  `chars` formula, raw query, and `CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off`;
  cost **US$0**. Report host load average: `4.08 4.26 5.00 2/1569 517154`.
  The addendum report carries the fixed contract legend and gates (protocol
  `retrieval-only (adapted: message-level; declared sets funes-memory +
  sharegpt-en)`; B/broken declare no embedding model loaded; shared-bank/no-ACL
  semantics; `leaks`/`abstention`/`as_of`/`lineage` explicit `n/a` with
  reasons).

### 9.2 Results

Published BM25 re-scored from pinned hits still matches the README table on
all four sets (`published_bm25_all_match: true`): funes-memory
42/89/112/0.261, swe-chat-zh 11/52/67/0.299, swe-chat-pt 10/23/28/0.444,
thomasmustier-pi-sessions 27/51/58/0.369 (`hit@1/hit@5/found@8/MRR`).

Per-set quality (`hit@1/hit@5/found@8/MRR`; B repeats 1 and 2 are identical;
broken repeats 1 and 2 are identical at 0):

| Set | Questions | B | Published BM25 | Broken |
| --- | ---: | --- | --- | --- |
| funes-memory | 240 | 34/91/111/0.235 | 42/89/112/0.261 | 0/0/0/0.000 |
| swe-chat-zh | 100 | 4/20/25/0.104 | 11/52/67/0.299 | 0/0/0/0.000 |
| swe-chat-pt | 36 | 9/23/26/0.436 | 10/23/28/0.444 | 0/0/0/0.000 |
| thomasmustier-pi-sessions | 100 | 27/50/56/0.361 | 27/51/58/0.369 | 0/0/0/0.000 |

B per-set resources and reply sizes (values are repeat 1 / repeat 2; chars
and tokens are mean / p50 / p95; search latency is p50/p95 ms):

| Set | Chars mean/p50/p95 | Tokens/query mean/p50/p95 | Ingest s (msg/s) | Query s | Runtime s | Search p50/p95 ms | Peak RSS MiB | DB MiB |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| funes-memory | 37169.31/20292.50/134324.00 | 9292.33/5073.12/33581.00 | 57.28/58.31 (675.7/663.8) | 210.95/233.08 | 268.25/291.41 | 857.38/1192.11 ; 840.53/1238.03 | 347.7/347.7 | 225.06/225.00 |
| swe-chat-zh | 14066.60/9106.00/47136.00 | 3516.65/2276.50/11784.00 | 149.44/162.94 (694.3/636.8) | 109.00/84.89 | 258.47/247.87 | 598.84/3225.60 ; 475.50/3093.64 | 635.6/635.6 | 561.82/561.22 |
| swe-chat-pt | 20120.11/19629.00/44568.00 | 5030.03/4907.25/11142.00 | 56.09/58.80 (686.0/654.3) | 16.91/47.47 | 73.01/106.31 | 441.78/661.98 ; 667.27/5152.33 | 635.6/635.6 | 222.05/221.86 |
| thomasmustier-pi-sessions | 29357.22/18319.50/91846.00 | 7339.31/4579.88/22961.50 | 389.63/246.25 (413.3/654.0) | 252.07/332.94 | 641.72/579.21 | 2270.00/3236.95 ; 3174.76/4579.32 | 1778.9/1815.8 | 1150.71/1148.79 |

Broken control per-set resources (repeat 1 / repeat 2; found@8=0 and MRR=0.000
on every repeat; 0 reply chars/tokens):

| Set | Ingest s | Runtime s | Search p50/p95 ms | Peak RSS MiB | DB MiB |
| --- | --- | --- | --- | --- | --- |
| funes-memory | 58.35/53.49 | 58.38/53.50 | 0.01/0.02 ; 0.02/0.04 | 152.2/152.3 | 225.00/224.49 |
| swe-chat-zh | 133.59/108.64 | 133.61/108.66 | 0.01/0.02 ; 0.02/0.03 | 327.6/329.4 | 562.09/562.60 |
| swe-chat-pt | 43.11/45.30 | 43.12/45.31 | 0.02/0.03 ; 0.01/0.02 | 153.1/150.8 | 222.16/222.07 |
| thomasmustier-pi-sessions | 209.69/192.70 | 209.70/192.72 | 0.01/0.02 ; 0.02/0.03 | 755.4/758.3 | 1148.92/1149.53 |

- **`score.py` / validation:** all 16 runs accepted by `score.py`
  (`score_py_ok: true`) and independently cross-checked by the Go metrics.
- **Determinism:** all 8 system/set pairs (B and broken across the 4 sets)
  produced identical hits/ranks across the 2 repeats (`hits_equal: true`,
  found@8/MRR range 0; per-set hits SHA-256 stable).
- **Interpretation vs published BM25:** B is below published BM25 on found@8
  and MRR on all four sets, and below on hit@1 except
  `thomasmustier-pi-sessions` where hit@1 ties at 27. This is the expected
  lexical-only, message-level adapted comparison (official BM25 tokenizes
  differently, especially on zh); zh/pt are secondary diagnostic sets and
  swe-chat-pt has n=36. Broken is 0 on all four sets.
- **Verdict unchanged:** the pre-registered decision rule in §3 is
  byte-identical to `8cc4592`; this addendum does not change it. The verdict
  remains **`gate-only`**, with **no canonical table row**. System C was still
  **not run** (budget cap/throughput unchanged; isolated probe projected
  326.26 min/repeat on `sharegpt-en` vs 45-min cap). The existing Phase 1,
  probe and blocked-note reports are untouched; this addendum is a new report
  pair only.
