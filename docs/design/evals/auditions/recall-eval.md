# recall-eval audition — OpenLore

- **Verdict:** blocked at Phase 1 checkpoint — published BM25 reproduces exactly
  (all 6 sets) and local `baseline.py` BM25 matches byte-for-byte on the deciding
  sets, but system B (and the shared `Search` path of C) fails on `funes-memory`
  with `SQL logic error: too many SQL variables` for a query that matches >32766
  memories; C ingest probe also fails the 45-min/repeat budget cap (7/200
  messages in ~10.5 min before it was killed). See §4–§5; Phase 2 not run.
- **Date:** 2026-12-26
- **Branch / base:** `erickdevup/audit-recall-eval` based on `bf79f62` (origin/main)
- **Harness:** `internal/bench/recall-eval/` (adapter, CLI, tests, README)
- **Reports (immutable):** `internal/bench/recall-eval/reports/` (blocker note;
  Phase 1 `recall-eval-phase1.{json,md}` and probe report were not emitted
  because both commands failed/were killed before completion)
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

## 4. Phase 1 results (blocked)

Command attempted (pre-registration commit `8cc4592`):

```sh
recall-eval phase1 --repeats 2 \
  --broken-binary /tmp/opencode/recall-eval-broken/bin/recall-eval \
  --broken-commit bf79f6207be0841e5b1edb0b69e0416b8fa08a67 \
  --broken-patch-note "temporary retrieval-off patch in internal/infra/sqlite/memory_service.go (Search and SearchLexical return empty results), scratch copy of base bf79f62; never committed" \
  --baseline-python /tmp/opencode/recall-eval/venv/bin/python \
  --hits-dir /tmp/opencode/openlore-bench/recall-eval/work/hits/phase1 \
  --out-dir internal/bench/recall-eval/reports --name recall-eval-phase1
```

The command verified all 47 pinned files and reproduced the published BM25
table exactly on all 6 sets (published-hits re-scoring with `score.py`; all
`hit@1/hit@5/found@8/MRR` and reply median match the README table):

| Set | hit@1 | hit@5 | found@8 | MRR | q | reply median chars |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| funes-memory | 42 | 89 | 112 | 0.261 | 240 | 16317 |
| sharegpt-en | 23 | 90 | 94 | 0.513 | 100 | 7904 |
| sharegpt-zh | 13 | 79 | 85 | 0.403 | 100 | 3680 |
| swe-chat-zh | 11 | 52 | 67 | 0.299 | 100 | 4314 |
| swe-chat-pt | 10 | 23 | 28 | 0.444 | 36 | 20900 |
| thomasmustier-pi-sessions | 27 | 51 | 58 | 0.369 | 100 | 17254 |

Local `baseline.py --sets funes-memory sharegpt-en --rerankers` also ran;
its hits files are byte-identical to the published BM25 hits
(`6c316878…` for funes-memory, `e15b9aa6…` for sharegpt-en) and score
identically. `RunPhase1` aborted afterwards and does not write its report on
error, so no `recall-eval-phase1.{json,md}` was emitted.

### 4.1 Blocker: SQLite variable limit inside `Store.Search` (blocking B and C)

System B (`funes-memory`, 38,703 non-empty messages) failed in repeat 1 while
answering `q011` (`"On a Mac, how did the LTO variants compare for funes's
release build?"`):

```text
recall-eval phase1: recall-eval: search question q011: sqlite: get sources for memories: SQL logic error: too many SQL variables (1)
```

Path: `Store.Search` → `lexicalCandidates` → `searchMemoryItems`
(`internal/infra/sqlite/memory_service.go:802`) collects **every** matching
memory id without a SQL `LIMIT`; `sourcesByMemoryIDs` then builds one `?`
placeholder per matched id (`memory_service.go:905`, error at `:926`).
`q011` tokenizes to OR terms including `"a"` and `"the"`, matching 33,398
messages in an independent FTS5 count on the same extracted texts — more than
modernc SQLite's compile-time `MAX_VARIABLE_NUMBER=32766` (and the default
`SQLITE_LIMIT_VARIABLE_NUMBER`). The failure is in the engine; this audition's
allowed edit surface (`internal/bench/recall-eval/**`) cannot patch it, and
changing the query/filter or sharding the bank would violate the pre-registered
mapping (verbatim query, no tag filter, one shared bank).

Affected scope: system **B** on `funes-memory` (observed), and system **C** by
construction (hybrid `Search` calls the same lexical branch first); any set
where a query matches >32766 memories is vulnerable. The broken build is not
affected (it returns empty before this path). Because `RunPhase1` aborts on the
first run error, the official Phase 1 runs of B/broken on the other 5 sets were
**not executed** and no Phase 1 report was written.

Exploratory pre-Phase-1 runs (not part of the official report, labels kept
separate): `sharegpt-en` B scored `hit@1=24, hit@5=89, found@8=93, MRR=0.511`
(median chars 8056.5) and the broken binary scored `0/0/0/0.000`; both were
accepted by `score.py`. The pre-registered rule's gate 2 (“OpenLore hits pass
`score.py` without error”) is not satisfied for `funes-memory` as long as
`Store.Search` errors; withholding the verdict until the engine/bug decision is
made. No engine change and no Phase 2 run were made.

## 5. Phase 2 probe (C hybrid granite fp32, 200 messages of funes-memory) — incomplete

Started `recall-eval probe --model ibm-granite/granite-embedding-97m-multilingual-r2
--model-cache /tmp/opencode/openlore-models --probe-messages 200 --cap-minutes 45`
on a fresh scratch hybrid bank using the exact adapter ingest path. After
**10 min 28 s** the process had ingested **7/200** messages (`select count(*)
from memories` on the scratch DB) and was still running; it was killed per
checkpoint instruction, so **no probe report JSON/MD was emitted**. Observed
rate is `<0.012 msg/s` (7 / ~628 s), projecting **>~3.5 million s (~970 h) per
repeat** for 38,703 funes-memory messages at that rate — far above the 45-min
cap. The log showed one GoMLX fallback at start:

```text
GoMLX: dynamic execution failed for model "main_graph"; retrying with concrete input shapes: ...
... axis #1 is dynamic for one operand, and the other is not 1 for BinaryOp (Add) ...
```

The 8th message in funes-memory order is 33,116 characters (first 200 messages
average 1,708 chars, max 33,116), so long-message embedding cost is a likely
contributor; the scratch WAL stopped growing at 12:03 (~2 min in). Host load
average was ~10.8 during the probe. Under the pre-registered budget rule, the
`funes-memory` C projection exceeds the cap; even if it did not, Phase 2 is
waiting on the coordinator/Missy continuation. No C run outside the stuck probe
was made.

## 6. Phase 2 results (C hybrid)

_(not run at checkpoint; requires explicit continuation after the probe result
and Missy's set-selection confirmation)_

## 7. Reproduce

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
(materialized symlinks in `$CACHE/materialized`); both match the table in §1/§4.
Plain scorer command:

```sh
python3 "$CACHE/repo/score.py" "$CACHE/repo/funes-memory/questions.jsonl" \
  "$CACHE/published-hits/6b23ae37ecc075d8acb8c073/funes-memory/bm25.jsonl"
```

Phase 1 (attempted; aborts on the funes-memory Search blocker in §4):

```sh
/tmp/opencode/recall-eval/bin/recall-eval phase1 --repeats 2 \
  --broken-binary /tmp/opencode/recall-eval-broken/bin/recall-eval \
  --broken-commit bf79f6207be0841e5b1edb0b69e0416b8fa08a67 \
  --broken-patch-note "temporary retrieval-off patch in internal/infra/sqlite/memory_service.go (Search and SearchLexical return empty results), scratch copy of base bf79f62; never committed" \
  --baseline-python /tmp/opencode/recall-eval/venv/bin/python \
  --hits-dir /tmp/opencode/openlore-bench/recall-eval/work/hits/phase1 \
  --out-dir internal/bench/recall-eval/reports --name recall-eval-phase1
```

Broken build (negative control, scratch only): copy the worktree (including
this package) excluding `.git/.atl/dist`, patch
`internal/infra/sqlite/memory_service.go` by inserting `return empty, nil`
after limit validation in `SearchLexical` and `Search`, then
`go build -o /tmp/opencode/recall-eval-broken/bin/recall-eval ./internal/bench/recall-eval/cmd`
(binary sha256 `ec6b783f743a6b01ed5987870c44b67d61022f0caaf7fcafbe2a39e190eb8bc5`;
patch diff below, never committed):

```diff
@@ -284,6 +284,8 @@
 		limit = *input.Limit
 	}
+	// BREAK (temporary recall-eval audition patch): retrieval off.
+	return empty, nil
 	keys := make([]string, 0, len(input.Tags))
@@ -467,6 +469,8 @@
 		limit = *input.Limit
 	}
+	// BREAK (temporary recall-eval audition patch): retrieval off.
+	return empty, nil
 	keys := make([]string, 0, len(input.Tags))
```

Probe (started; killed at 7/200 messages, see §5):

```sh
/tmp/opencode/recall-eval/bin/recall-eval probe \
  --model ibm-granite/granite-embedding-97m-multilingual-r2 \
  --model-cache /tmp/opencode/openlore-models --probe-messages 200 \
  --cap-minutes 45 --out-dir internal/bench/recall-eval/reports \
  --name recall-eval-probe
```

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
