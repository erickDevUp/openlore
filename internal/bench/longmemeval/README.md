# LongMemEval-S cleaned retrieval-only diagnostic

Additive, deterministic retrieval-only diagnostic that drives the **installed
`openlore` binary as an MCP stdio black box** over a frozen 30-question
LongMemEval-S cleaned subset and reports retrieval quality. It is measurement
tooling only: no engine, MCP, retrieval, stemmer, stopword, fusion or switch
code is involved or tuned.

> **Caveat:** 30-question non-abstention stratified subset; directional
> diagnostic, not comparable to official LongMemEval leaderboard numbers;
> English-only; no LLM judge.

> **Status:** the hybrid subset30 path (~5 h per run; n=30, so ~3.3 pp per
> question) is **no longer used as a gate**. The lexical-only variant (~4 min
> per run) remains as a cheap sanity check. A serious second table would need
> a separately frozen larger subset that includes `has_answer` evidence and
> `_abs` abstention questions, run in lexical-only mode; that subset is not
> defined or run here. Existing reports and harness are retained unchanged.

This is a second diagnostic beside LoCoMo to check whether FTS5 v3 retrieval
changes generalize instead of overfitting LoCoMo. The frozen subset30 retains
historical **hybrid** reports (C: e5-small embeddings, sequential 1-a-1
ingest; ~5 h per run; not a gate) and **lexical-only** reports (B: no
embeddings; ~4 min per run; the retained sanity check), plus a cheap
lexical-only ablation without neighbor expansion. Reports keep their original
metadata and mode notes.

| Engine | Source | Mode | Report |
| --- | --- | --- | --- |
| v2 (`openlore` from `main` @ `61c04791699452062634884971cf5867db66e8d2`) | default engine before FTS5 v3 | historical hybrid (C), not a gate | [reports/longmemeval-retrieval-v2.md](reports/longmemeval-retrieval-v2.md) |
| v3 (`openlore` from `erickDevUp/openlore-fts5-v3` @ `b4213d1527c238fd60a59016b2299f0a2ffbfeb6`) | FTS5 v3 retrieval candidate | historical hybrid (C), not a gate | [reports/longmemeval-retrieval-v3.md](reports/longmemeval-retrieval-v3.md) |
| v3 (`openlore-fts5-v3` @ `b4213d1`) | FTS5 v3 retrieval candidate | historical hybrid ablation, no-neighbors (not a gate) | [reports/longmemeval-retrieval-v3-no-neighbors.md](reports/longmemeval-retrieval-v3-no-neighbors.md) |
| v2 (`main` @ `61c0479`) | default engine before FTS5 v3 | lexical-only sanity check (B), no embeddings | [reports/longmemeval-lexical-v2.md](reports/longmemeval-lexical-v2.md) |
| v3 (`openlore-fts5-v3` @ `b4213d1`) | FTS5 v3 retrieval candidate | lexical-only sanity check (B), no embeddings | [reports/longmemeval-lexical-v3.md](reports/longmemeval-lexical-v3.md) |
| v3 (`openlore-fts5-v3` @ `b4213d1`) | FTS5 v3 retrieval candidate | lexical-only ablation, no-neighbors | [reports/longmemeval-lexical-v3-no-neighbors.md](reports/longmemeval-lexical-v3-no-neighbors.md) |
| granite-fp32 (`openlore` from `erickDevUp/openlore-embedding` @ `3e63250a65c1f7ef7250dc4e885f890a45640143`) | post-flip granite fp32 default | hybrid default (C), directional diagnostic, not a gate | [reports/longmemeval-retrieval-granite-fp32.md](reports/longmemeval-retrieval-granite-fp32.md) |

## Historical hybrid results (C: v2 vs v3, n=30; not a gate)

These hybrid subset30 runs are retained as immutable evidence and are no longer
an acceptance gate. The two historical hybrid runs are sequential on the same
host, one question at a time, 1-a-1 MCP ingest/search (no batching), with the
default new-bank hybrid
configuration (`intfloat/multilingual-e5-small`, `top_k=10`, `memory_search`
limit 100) and no explicit bank config. Run order: v2 02:19:27Z→07:24:29Z,
v3 07:24:29Z→12:41:21Z. The hybrid `hybrid-v3-no-neighbors` ablation
(2026-12-23T14:22:31Z→20:17:51Z, same rules/settings but `--no-neighbors`
omits `turn_id` at ingest) overlapped with the LoCoMo v3 no-neighbors run
(16:30:14Z→17:08:02Z) on the same 2-core host; its complete-evidence and
ranking scores are valid deterministic metrics, while its runtime and latency
are contaminated by CPU contention and must not be used for latency claims.
Hybrid reports record harness binary sha256
`8d9507b8c692ec943baf31c31e0133a31e397f8a0b315fc22a25fc3999fc971b`; lexical
reports used `6a54c3ba...` (before the optional `--no-neighbors` flag was
added) and the no-neighbors report used `2801f2e1...`; normal mapping/tags and
scoring rules are identical across them. All runs use the same frozen subset30
sha256 `a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae`,
source full-file sha256
`d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442`, Qwen3-0.6B
tokenizer sha256
`aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, 1,463
sessions, 15,061 turns read-back verified and 52 expected evidence turns.

| Engine | Engine commit | Engine binary sha256 | Runtime | Latency mean / p50 / p95 (ms) |
| --- | --- | --- | --- | --- |
| hybrid-v2 | `61c04791699452062634884971cf5867db66e8d2` | `97afbbabc9c20411f99bc7c44dafa7310e788e4b2c3b56cd8a664809eb30a58f` | 18293.78 s (~5 h 05 m) | 157.561 / 140.988 / 289.690 |
| hybrid-v3 | `b4213d1527c238fd60a59016b2299f0a2ffbfeb6` | `e82bcc82b3327f22e03851cf7237c2582c8ab8c5988c6f511952bec1a84bd576` | 19012.19 s (~5 h 17 m) | 177.355 / 165.092 / 298.429 |
| hybrid-v3-no-neighbors | `b4213d1527c238fd60a59016b2299f0a2ffbfeb6` | `e82bcc82b3327f22e03851cf7237c2582c8ab8c5988c6f511952bec1a84bd576` | 21319.26 s (~5 h 55 m; parallel-run caveat) | 357.773 / 181.155 / 412.999 (contaminated) |

Complete evidence (overall, n=30; hits/percent):

| Engine | five (first 5 results) | short (400 tokens) | long (1200 tokens) |
| --- | --- | --- | --- |
| hybrid-v2 | 22/30 (73.33%) | 13/30 (43.33%) | 22/30 (73.33%) |
| hybrid-v3 | 16/30 (53.33%) | 8/30 (26.67%) | 15/30 (50.00%) |
| v3 − v2 | −6 (−20.00 pp) | −5 (−16.67 pp) | −7 (−23.33 pp) |
| hybrid-v3-no-neighbors | 21/30 (70.00%) | 13/30 (43.33%) | 21/30 (70.00%) |
| v3 no-neighbors − v3 | +5 (+16.67 pp) | +5 (+16.67 pp) | +6 (+20.00 pp) |
| v3 no-neighbors − v2 | −1 (−3.33 pp) | 0 (0.00 pp) | −1 (−3.33 pp) |

Complete evidence by `question_type` (five / short / long hits out of 5 each):

| question_type | hybrid-v2 | hybrid-v3 | hybrid-v3-no-neighbors |
| --- | --- | --- | --- |
| single-session-user | 3 / 2 / 3 | 3 / 2 / 3 | 3 / 2 / 3 |
| single-session-assistant | 5 / 4 / 5 | 5 / 4 / 5 | 5 / 4 / 5 |
| single-session-preference | 3 / 2 / 3 | 2 / 1 / 2 | 3 / 1 / 3 |
| temporal-reasoning | 4 / 1 / 3 | 2 / 1 / 2 | 3 / 1 / 3 |
| knowledge-update | 5 / 2 / 5 | 3 / 0 / 3 | 5 / 3 / 5 |
| multi-session | 2 / 2 / 3 | 1 / 0 / 0 | 2 / 2 / 2 |

Ranking overall (top-10; n=30):

| Engine | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| hybrid-v2 | 0.6917 | 0.9333 | 0.9917 | 0.9583 | 0.9552 |
| hybrid-v3 | 0.6417 | 0.9333 | 0.9917 | 0.9178 | 0.9297 |
| v3 − v2 | −0.0500 | 0 | 0 | −0.0406 | −0.0255 |
| hybrid-v3-no-neighbors | 0.6417 | 0.9333 | 0.9917 | 0.9178 | 0.9297 |

Ranking by `question_type`:

| question_type | hybrid-v2 (R@1 / R@3 / R@10 / MRR / nDCG@10) | hybrid-v3 (R@1 / R@3 / R@10 / MRR / nDCG@10) | hybrid-v3-no-neighbors (R@1 / R@3 / R@10 / MRR / nDCG@10) |
| --- | --- | --- | --- |
| single-session-user | 1 / 1 / 1 / 1 / 1 | 0.8 / 0.8 / 1 / 0.84 / 0.8774 | 0.8 / 0.8 / 1 / 0.84 / 0.8774 |
| single-session-assistant | 1 / 1 / 1 / 1 / 1 | 1 / 1 / 1 / 1 / 1 | 1 / 1 / 1 / 1 / 1 |
| single-session-preference | 0.6 / 0.8 / 1 / 0.75 / 0.8123 | 0.6 / 1 / 1 / 0.7667 / 0.8262 | 0.6 / 1 / 1 / 0.7667 / 0.8262 |
| temporal-reasoning | 0.65 / 0.9 / 0.95 / 1 / 0.9347 | 0.55 / 0.9 / 0.95 / 0.9 / 0.8938 | 0.55 / 0.9 / 0.95 / 0.9 / 0.8938 |
| knowledge-update | 0.5 / 1 / 1 / 1 / 1 | 0.5 / 1 / 1 / 1 / 1 | 0.5 / 1 / 1 / 1 / 1 |
| multi-session | 0.4 / 0.9 / 1 / 1 / 0.9839 | 0.4 / 0.9 / 1 / 1 / 0.9805 | 0.4 / 0.9 / 1 / 1 / 0.9805 |

Lexical (B) vs hybrid (C) on the same engines/subset:

| Engine | Mode | five | short | long | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| v2 | B lexical | 19/30 (63.33%) | 12/30 (40.00%) | 19/30 (63.33%) | 0.6417 | 0.8500 | 0.9417 | 0.9037 | 0.8887 |
| v2 | C hybrid | 22/30 (73.33%) | 13/30 (43.33%) | 22/30 (73.33%) | 0.6917 | 0.9333 | 0.9917 | 0.9583 | 0.9552 |
| v2 C − B | — | +3 (+10.00 pp) | +1 (+3.33 pp) | +3 (+10.00 pp) | +0.0500 | +0.0833 | +0.0500 | +0.0546 | +0.0664 |
| v3 | B lexical | 18/30 (60.00%) | 10/30 (33.33%) | 15/30 (50.00%) | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 |
| v3 | C hybrid | 16/30 (53.33%) | 8/30 (26.67%) | 15/30 (50.00%) | 0.6417 | 0.9333 | 0.9917 | 0.9178 | 0.9297 |
| v3 C − B | — | −2 (−6.67 pp) | −2 (−6.67 pp) | 0 (0.00 pp) | −0.0500 | +0.0583 | +0.0083 | −0.0322 | −0.0110 |

Hybrid reading: with e5-small hybrid retrieval, v2 complete evidence is
+3/+1/+3 hits over v2 lexical and all five ranking metrics improve; v3 hybrid
is −2/−2/0 hits vs v3 lexical and below v2 hybrid on complete evidence
(−6/−5/−7 hits) and on Recall@1/MRR/nDCG@10, while Recall@3/Recall@10 tie v2
hybrid. Complete-evidence drops for v3 hybrid come from preference,
temporal-reasoning, knowledge-update and multi-session, with user/assistant
unchanged. A spot-check of the per-question v2→v3 hybrid diffs found 6
complete-evidence `five` losses and 0 gains (temporal-reasoning 2,
knowledge-update 2, single-session-preference 1, multi-session 1); in the
lost cases the expected evidence falls in rank and extra neighbor turns from
the expected sessions occupy more of the top-10 (examples: `505af2f5` evidence
rank 2→7 and extra turns 1→2; `993da5e2` evidence 5→8 and extra 4→8;
`6a27ffc2` evidence ranks 2,3→4,6 and extra 6→8), the same neighbor pattern
seen in the lexical no-neighbors ablation. With n=30 and 5 questions per type
this is a directional diagnostic; no retrieval behavior was tuned.

Hybrid v3 no-neighbors comparison: disabling ±1 neighbors recovers +5/+5/+6
complete-evidence hits over hybrid-v3 (five/short/long; +16.67/+16.67/+20.00
pp), bringing it close to hybrid-v2 (−1/0/−1 hits vs v2). Its ranking is
identical to hybrid-v3 overall and by type (vs v2 hybrid: R@1 −0.0500, R@3 0,
R@10 0, MRR −0.0406, nDCG@10 −0.0255). This run overlapped with the LoCoMo v3
no-neighbors run (16:30:14Z→17:08:02Z) on the same 2-core host, so its reported
runtime/latency are contaminated by CPU contention and must not be used for
latency claims; complete-evidence and ranking remain deterministic and valid.
Owner direction: keep v2; v3 is out (stemming not needed); this report is
committed as evidence.

## Granite fp32 default hybrid run (post-flip, n=30; not a gate)

After the engine default flipped to granite fp32, one hybrid subset30 run was
repeated with the same frozen dataset/tokenizer, mapping, rules and 1-a-1 MCP
ingest/search path, with the default new-bank hybrid configuration
(`ibm-granite/granite-embedding-97m-multilingual-r2`, fp32 `onnx/model.onnx`,
`top_k=10`, `memory_search` limit 100) and no explicit bank config. Engine
label `granite-fp32`, engine commit
`3e63250a65c1f7ef7250dc4e885f890a45640143` (code commit `6e95cbc`), openlore
binary sha256
`9c288fa9b60f5f6c9b3ab3ef8da3b317cbd7c9f7ea1d981435094bcf42ba49c9`, harness
binary sha256
`5d37bc36355e5f12f83623ed926ccea57b95dc4b916e2723c39a7f6564d2b1e1`. No
retrieval logic, rules or flags changed; only the default-hybrid model
metadata/notes and tests were updated from e5-small to granite fp32.

Runtime/suspend note: the host was suspended (lid closed) from 00:52:53 to
10:25:44 local time (9 h 33 m) while one question's ingest was running. The
reported `runtime_seconds` 29163.50 s (~8 h 06 m) is active runtime (the Go
monotonic clock excludes suspend); wall-clock elapsed from `/usr/bin/time -v`
was 17:38:51. No `memory_search` was in flight during the suspend, so the
complete-evidence, ranking and latency metrics are unaffected.
`/usr/bin/time -v`: 86% CPU, max RSS 2,022,952 KB (~1.93 GiB), 0 swaps,
1,619,920 major page faults.

Complete evidence (overall, n=30; hits/percent):

| Engine | five (first 5 results) | short (400 tokens) | long (1200 tokens) |
| --- | --- | --- | --- |
| granite-fp32 | 17/30 (56.67%) | 10/30 (33.33%) | 18/30 (60.00%) |
| hybrid-v3 | 16/30 (53.33%) | 8/30 (26.67%) | 15/30 (50.00%) |
| hybrid-v2 | 22/30 (73.33%) | 13/30 (43.33%) | 22/30 (73.33%) |
| granite − v3 | +1 (+3.33 pp) | +2 (+6.67 pp) | +3 (+10.00 pp) |
| granite − v2 | −5 (−16.67 pp) | −3 (−10.00 pp) | −4 (−13.33 pp) |

Complete evidence by `question_type` (five / short / long hits out of 5 each):

| question_type | granite-fp32 | hybrid-v3 | hybrid-v2 |
| --- | --- | --- | --- |
| single-session-user | 3 / 2 / 4 | 3 / 2 / 3 | 3 / 2 / 3 |
| single-session-assistant | 4 / 4 / 4 | 5 / 4 / 5 | 5 / 4 / 5 |
| single-session-preference | 3 / 3 / 3 | 2 / 1 / 2 | 3 / 2 / 3 |
| temporal-reasoning | 3 / 1 / 2 | 2 / 1 / 2 | 4 / 1 / 3 |
| knowledge-update | 4 / 0 / 4 | 3 / 0 / 3 | 5 / 2 / 5 |
| multi-session | 0 / 0 / 1 | 1 / 0 / 0 | 2 / 2 / 3 |

Ranking overall (top-10; n=30):

| Engine | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| granite-fp32 | 0.6417 | 0.9000 | 0.9750 | 0.9150 | 0.9207 |
| hybrid-v3 | 0.6417 | 0.9333 | 0.9917 | 0.9178 | 0.9297 |
| hybrid-v2 | 0.6917 | 0.9333 | 0.9917 | 0.9583 | 0.9552 |
| granite − v3 | 0 | −0.0333 | −0.0167 | −0.0028 | −0.0090 |
| granite − v2 | −0.0500 | −0.0333 | −0.0167 | −0.0433 | −0.0345 |

Ranking by `question_type` (R@1 / R@3 / R@10 / MRR / nDCG@10):

| question_type | granite-fp32 | hybrid-v3 | hybrid-v2 |
| --- | --- | --- | --- |
| single-session-user | 1 / 1 / 1 / 1 / 1 | 0.8 / 0.8 / 1 / 0.84 / 0.8774 | 1 / 1 / 1 / 1 / 1 |
| single-session-assistant | 1 / 1 / 1 / 1 / 1 | 1 / 1 / 1 / 1 / 1 | 1 / 1 / 1 / 1 / 1 |
| single-session-preference | 0.4 / 0.8 / 1 / 0.64 / 0.7297 | 0.6 / 1 / 1 / 0.7667 / 0.8262 | 0.6 / 0.8 / 1 / 0.75 / 0.8123 |
| temporal-reasoning | 0.65 / 0.9 / 0.95 / 1 / 0.9415 | 0.55 / 0.9 / 0.95 / 0.9 / 0.8938 | 0.65 / 0.9 / 0.95 / 1 / 0.9347 |
| knowledge-update | 0.5 / 1 / 1 / 1 / 1 | 0.5 / 1 / 1 / 1 / 1 | 0.5 / 1 / 1 / 1 / 1 |
| multi-session | 0.3 / 0.7 / 0.9 / 0.85 / 0.8528 | 0.4 / 0.9 / 1 / 1 / 0.9805 | 0.4 / 0.9 / 1 / 1 / 0.9839 |

Runtime and `memory_search` latency (ms):

| Engine | Runtime (active) | Mean | p50 | p95 |
| --- | --- | --- | --- | --- |
| granite-fp32 | 29163.50 s (~8 h 06 m; excludes host suspend) | 240.755 | 228.716 | 447.557 |
| hybrid-v3 | 19012.19 s (~5 h 17 m) | 177.355 | 165.092 | 298.429 |
| hybrid-v2 | 18293.78 s (~5 h 05 m) | 157.561 | 140.988 | 289.690 |

Granite reading: granite fp32 hybrid beats hybrid-v3 on complete evidence
(+1/+2/+3 hits; +3.33/+6.67/+10.00 pp) but stays below hybrid-v2
(−5/−3/−4 hits). Against v3 the gains come from single-session-preference
(+1/+2/+1), knowledge-update (+1/0/+1), temporal-reasoning (+1/0/0) and
single-session-user long (+1), with single-session-assistant (−1/0/−1) and
multi-session (−1/0/+1) mixed. Ranking is tied with v3 on Recall@1 (0.6417)
and slightly below on Recall@3/Recall@10/MRR/nDCG@10 (still above v3 on
temporal-reasoning and below on preference and multi-session), and below
hybrid-v2 on all five metrics overall. Active runtime is ~1.53× hybrid-v3 and
mean `memory_search` latency ~1.36×; the host had other desktop workloads and
swap pressure during this run, so runtime and latency are host/load dependent
while complete-evidence and ranking metrics are deterministic. No retrieval
behavior was tuned.

## Probe: why batched embedding ingest was not used

Before the hybrid runs, one question (`18bc8abd`, knowledge-update, 44
sessions / 436 turns) was used to compare the normal 1-a-1 hybrid path against
a candidate faster path: fresh bank in lexical mode (`openlore bank
set-embedding --db <tmp> --bank default --clear`), MCP ingest without
embeddings, close MCP, run `openlore bank set-embedding --db <tmp> --bank
default` to reindex in batches (`embeddingBatchSize=16`), then restart MCP and
query hybrid, using isolated DBs per path/engine.

Result: **results were exactly equivalent, but the batched path was 2.8×
slower**, so it was not used for any official hybrid number (official runs are
1-a-1 sequential). On v2:
- Canonical top-100 comparison: 0/100 differences in ordered
  `kind`/`session`/`turn_id`/`content` (and content sha256); top-10 prefix,
  complete-evidence five/short/long (true/false/true) and ranking metrics were
  identical. Raw item IDs differ 100/100 because IDs are per-DB ULIDs, while
  their tag/content mapping is identical in all 100 positions.
- Batch path timings: clear 0.025 s; lexical MCP startup 0.006 s; lexical
  ingest 0.917 s (436 memories/events, 0 embeddings); `bank set-embedding`
  batch16 reindex **1579.330 s** (26.3 min; indexed 436 memories, 0 chunks;
  436 embeddings after); second MCP startup 1.842 s; query 0.266 s + reads
  0.038 s; total **1582.6 s**.
- Current 1-a-1 path timings: startup 0.946 s; ingest **569.926 s** (9.5 min;
  1.307 s/turn); query 0.112 s + reads 0.021 s; total **571.1 s** (436/436/436
  memories/events/embeddings).

The batch16 reindex uses padded ONNX batches, which is costlier than 1-a-1
embedding on LongMemEval's long turns (~1090 chars average vs ~124 in LoCoMo);
v3's equivalent batch probe was not run because batch was rejected as slower.
Raw probe evidence (scratch, not committed):
`/tmp/opencode/longmemeval-bench/probe/{v2-batch,v2-current}.json` and
`/tmp/opencode/longmemeval-bench/probe-v2.log`.

## Lexical-only results (v2 vs v3, n=30; sanity check)

Run metadata (both reports; they retain the preliminary lexical-only mode
notes recorded at generation): same frozen subset30 sha256
`a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae`,
source full-file sha256 `d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442`,
Qwen3-0.6B tokenizer sha256
`aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`,
harness binary sha256 `6a54c3ba2b97856bc0d1d17677e22793b36111e0f6a95d1486c72e3295ca5bde`,
1,463 sessions, 15,061 turns read-back verified, 52 expected evidence turns.
Both runs were sequential on the same host with `--lexical-only`; each fresh
per-question bank ran `openlore bank set-embedding --db <tmp> --bank default --clear`
before ingest/search, so no embedding model was loaded.

| Engine | Engine commit | Engine binary sha256 | Runtime | Latency mean / p50 / p95 (ms) |
| --- | --- | --- | --- | --- |
| lexical-v2 | `61c04791699452062634884971cf5867db66e8d2` | `97afbbabc9c20411f99bc7c44dafa7310e788e4b2c3b56cd8a664809eb30a58f` | 65.92 s | 17.962 / 12.647 / 39.473 |
| lexical-v3 | `b4213d1527c238fd60a59016b2299f0a2ffbfeb6` | `e82bcc82b3327f22e03851cf7237c2582c8ab8c5988c6f511952bec1a84bd576` | 45.07 s | 24.785 / 22.393 / 41.935 |

Complete evidence (overall, n=30; hits/percent):

| Engine | five (first 5 results) | short (400 tokens) | long (1200 tokens) |
| --- | --- | --- | --- |
| lexical-v2 | 19/30 (63.33%) | 12/30 (40.00%) | 19/30 (63.33%) |
| lexical-v3 | 18/30 (60.00%) | 10/30 (33.33%) | 15/30 (50.00%) |
| v3 − v2 | −1 (−3.33 pp) | −2 (−6.67 pp) | −4 (−13.33 pp) |

Complete evidence by `question_type` (five / short / long hits out of 5 each):

| question_type | lexical-v2 | lexical-v3 |
| --- | --- | --- |
| single-session-user | 4 / 3 / 4 | 4 / 3 / 4 |
| single-session-assistant | 5 / 4 / 4 | 5 / 4 / 4 |
| single-session-preference | 2 / 1 / 3 | 2 / 1 / 2 |
| temporal-reasoning | 3 / 2 / 3 | 3 / 2 / 3 |
| knowledge-update | 4 / 1 / 4 | 3 / 0 / 2 |
| multi-session | 1 / 1 / 1 | 1 / 0 / 0 |

Ranking overall (top-10; n=30):

| Engine | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| lexical-v2 | 0.6417 | 0.8500 | 0.9417 | 0.9037 | 0.8887 |
| lexical-v3 | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 |
| v3 − v2 | +0.0500 | +0.0250 | +0.0417 | +0.0463 | +0.0519 |

Ranking by `question_type`:

| question_type | lexical-v2 (R@1 / R@3 / R@10 / MRR / nDCG@10) | lexical-v3 (R@1 / R@3 / R@10 / MRR / nDCG@10) |
| --- | --- | --- |
| single-session-user | 1 / 1 / 1 / 1 / 1 | 1 / 1 / 1 / 1 / 1 |
| single-session-assistant | 1 / 1 / 1 / 1 / 1 | 1 / 1 / 1 / 1 / 1 |
| single-session-preference | 0.4 / 0.6 / 1 / 0.6 / 0.6985 | 0.6 / 0.6 / 1 / 0.7 / 0.7723 |
| temporal-reasoning | 0.65 / 0.8 / 0.85 / 1 / 0.8644 | 0.65 / 0.8 / 0.95 / 1 / 0.9142 |
| knowledge-update | 0.5 / 1 / 1 / 1 / 1 | 0.5 / 1 / 1 / 1 / 1 |
| multi-session | 0.3 / 0.7 / 0.8 / 0.8222 / 0.7697 | 0.4 / 0.85 / 0.95 / 1 / 0.9575 |

## Cheap ablation: v3 lexical-only without neighbor expansion

`--no-neighbors` (ablation only, not a normal configuration) omits the
`turn_id` tag at ingest while keeping the `session` tag; FTS5 v3 neighbor
expansion needs both tags, so ±1 neighbor insertion is inactive. Everything
else is identical (same subset30, tags minus `turn_id`, limit 100, top_k 10,
rules/tokenizer). The report metadata records `no_neighbors=true`,
`ablation=no-neighbors` and the ablated ingest mapping.

v3 no-neighbors report: [reports/longmemeval-lexical-v3-no-neighbors.md](reports/longmemeval-lexical-v3-no-neighbors.md)
(harness binary sha256 `2801f2e18f6dbfa3077c528ea068d1c5217a8a409beae3be87410f686878d5e2`,
runtime 241.08 s; that run happened under heavy host load from an unrelated
process, so latency/runtime is not comparable to the earlier runs, scores are
deterministic).

| Engine / mode | five | short | long | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| v2 lexical | 19/30 (63.33%) | 12/30 (40.00%) | 19/30 (63.33%) | 0.6417 | 0.8500 | 0.9417 | 0.9037 | 0.8887 |
| v3 lexical (neighbors) | 18/30 (60.00%) | 10/30 (33.33%) | 15/30 (50.00%) | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 |
| v3 lexical no-neighbors | 20/30 (66.67%) | 14/30 (46.67%) | 19/30 (63.33%) | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 |

Complete evidence by `question_type` (five / short / long hits out of 5):

| question_type | v2 lexical | v3 lexical (neighbors) | v3 lexical no-neighbors |
| --- | --- | --- | --- |
| single-session-user | 4 / 3 / 4 | 4 / 3 / 4 | 4 / 3 / 4 |
| single-session-assistant | 5 / 4 / 4 | 5 / 4 / 4 | 5 / 4 / 5 |
| single-session-preference | 2 / 1 / 3 | 2 / 1 / 2 | 2 / 1 / 2 |
| temporal-reasoning | 3 / 2 / 3 | 3 / 2 / 3 | 3 / 2 / 2 |
| knowledge-update | 4 / 1 / 4 | 3 / 0 / 2 | 4 / 2 / 4 |
| multi-session | 1 / 1 / 1 | 1 / 0 / 0 | 2 / 2 / 2 |

Ablation reading: v3 ±1 neighbor expansion explains the lexical-only
complete-evidence drop. With neighbors off, v3 recovers +2/+4/+4 hits
(five/short/long) over v3-with-neighbors (+6.67/+13.33/+13.33 pp) and is +1/+2/0
vs v2 lexical; knowledge-update and multi-session recover the most, with one
temporal-reasoning long regression. Session ranking is identical with or
without neighbors here (overall and per type), so this metric did not show the
neighbor-driven ranking inflation on this subset mapping. The optional v3
without-stemming ablation was not run: the engine exposes no switch and
changing retrieval code is out of scope. n=30 directional diagnostic only.

## Future larger subset (not defined or run)

If a second serious table is wanted later, define a separate frozen subset
larger than subset30 that includes both `has_answer` evidence and `_abs`
abstention questions, and run it in lexical-only mode (`--lexical-only`) so
runs stay cheap. Do not change subset30 or reuse its reports for that table;
this is future scope only and has not been defined or run here.

## Dataset (not committed)

- Source: [`xiaowu0162/longmemeval-cleaned`](https://huggingface.co/datasets/xiaowu0162/longmemeval-cleaned),
  file `longmemeval_s_cleaned.json`, license MIT, English only.
- Full 500-question source SHA-256: `d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442`
  (265 MiB; not kept on disk or committed).
- Pinned 30-question subset file (kept only outside the repo):
  `longmemeval_s_cleaned_subset30.json` (16,071,814 bytes, 30 questions,
  1,463 sessions, 15,061 turns), SHA-256
  `a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae`.
- The harness verifies the pinned subset SHA-256 on load (or the pinned full
  source SHA-256 if the full file is supplied) and fails loudly on mismatch.
- The dataset, tokenizer, model weights, temp DBs and scratch work dirs are
  never committed.

## Fixed subset selection (frozen before any run)

1. Exclude abstention questions whose `question_id` ends in `_abs` (30 of the
   500 source questions; abstention questions have no `has_answer` turns or
   session evidence). They are never scored or queried in this slice.
2. For each of the six `question_type`s (`single-session-user`,
   `single-session-assistant`, `single-session-preference`,
   `temporal-reasoning`, `knowledge-update`, `multi-session`), rank the
   non-abstention questions by
   `sha256("openlore-lme-v1:" + question_id)` ascending (tie-break
   `question_id` ascending) and take the first **5** → **30 questions**.
3. The selection was frozen before any run and is not changed after seeing
   results.

Exact 30 selected `question_id`s (sorted):

`07b6f563`, `10d9b85a`, `16c90bf4`, `18bc8abd`, `1c0ddc50`, `1e043500`,
`26bdc477`, `2ce6a0f2`, `4388e9dd`, `505af2f5`, `50635ada`, `54026fce`,
`5809eb10`, `5d3d2817`, `67e0d0f2`, `681a1674`, `6a27ffc2`, `71017276`,
`75499fd8`, `778164c6`, `8e9d538c`, `993da5e2`, `ad7109d1`, `b0479f84`,
`b46e15ed`, `cc5ded98`, `fca762bc`, `gpt4_e05b82a6`, `gpt4_e072b769`,
`gpt4_fa19884d`.

## Ingest and retrieval mapping

- One fresh isolated temp SQLite DB/bank per question (never shared between
  questions; the temp dir is removed after each question), under `--work-dir`
  (`/tmp/opencode` for the committed runs).
- Each question spawns `openlore mcp --db <tmp>/openlore.db --bank default`
  with the inherited environment (including `OPENLORE_MODEL_CACHE`), performs
  the MCP `initialize` / `notifications/initialized` handshake, and ingests
  every turn of `haystack_sessions` in order via `memory_remember`:
  - `content` = the turn `content` verbatim, read back via `memory_read` and
    verified byte-identical (no truncation);
  - `kind` = `"turn"`;
  - `tags` = `{session: haystack_session_ids[i], turn_id: "turn-<j>"}` where
    `j` is the zero-based turn index within that session. This makes FTS5 v3
    ±1 neighbor expansion active on the same mapping; the v2 binary ignores
    those tags (no neighbor expansion).
- Default bank retrieval config for hybrid runs: hybrid default, currently the
  granite fp32 default (`ibm-granite/granite-embedding-97m-multilingual-r2`,
  `onnx/model.onnx`; historical hybrid reports used e5-small per their
  metadata), `top_k=10`; no explicit bank config. Lexical-only runs clear it
  before ingest/search (no embedding model loaded).
- One `memory_search {query: <raw question verbatim>, limit: 100}` per
  question.
- Some source samples repeat a session id in `haystack_session_ids`; the
  mapping above is applied verbatim as specified, without renaming tags.

## Metrics

Reuses LoCoMo v2 complete-evidence rules and Qwen3-0.6B token cutoffs
(`five` = first 5 results, `short` = first 400 tokens, `long` = first 1200
tokens of the newline-joined ordered result `content`s; whitespace-normalized
returned text must contain every expected evidence item in full):

- Expected evidence turns: every turn with `has_answer == true` in the
  question (asserted at least one for every selected non-abstention question).
  Identical text can satisfy multiple evidence turns.
- Ranking (v1-compatible top-10): expected evidence sessions are
  `answer_session_ids`; each returned item is mapped through `memory_read` to
  its `session` tag (deduplicating repeated session identities keeping first),
  and the first 10 returned identities of the limit-100 response are scored
  with Recall@1/3/10, MRR and nDCG@10 via `internal/evals.ComputeRanking`.
- Reports include counts, complete evidence overall and by `question_type`,
  ranking overall and by `question_type`, latency (`memory_search` mean, p50,
  p95) and total runtime, plus per-question raw metrics and returned tag
  references in JSON.
- Both engine reports record the engine commit, engine binary SHA-256, harness
  binary SHA-256, dataset hashes (loaded subset file, source full file, subset)
  and tokenizer SHA-256.

## How to run

```sh
# 1. Build the harness and an openlore engine binary outside the repo.
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o /tmp/longmemeval-bench/bin/openlore-bench ./cmd/openlore-bench
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o /tmp/longmemeval-bench/bin/openlore-v2 ./cmd/openlore

# 2. Historical hybrid run (not a gate; sequential per engine).
OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models \
  /tmp/longmemeval-bench/bin/openlore-bench longmemeval \
  --openlore /tmp/longmemeval-bench/bin/openlore-v2 \
  --dataset /tmp/opencode/longmemeval-inspect/longmemeval_s_cleaned_subset30.json \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --engine-label v2 --engine-commit 61c04791699452062634884971cf5867db66e8d2 \
  --work-dir /tmp/longmemeval-bench/work-v2 \
  --out-json internal/bench/longmemeval/reports/longmemeval-retrieval-v2.json \
  --out-md internal/bench/longmemeval/reports/longmemeval-retrieval-v2.md
```

Flags: `--openlore`, `--dataset` (required; SHA-256 verified), `--tokenizer`
(required; Qwen3-0.6B `tokenizer.json`), `--out-json`, `--out-md`,
`--work-dir`, optional `--engine-label` and `--engine-commit`, `-h/--help`.
Paths default to `internal/bench/longmemeval/reports/longmemeval-retrieval.{json,md}`.
The historical hybrid runs used the defaults (no `--lexical-only`/`--no-neighbors`);
they are retained for history and are not a gate. `--no-neighbors` exists only
for the ablation described above. For the retained lexical-only sanity check,
add `--lexical-only` (the harness then
executes `openlore bank set-embedding --db <tmp> --bank default --clear` on
each fresh per-question DB before starting MCP/ingest/search; the report
metadata records `retrieval_mode=lexical-only`, `lexical_only=true`, the mode
note, and the model fields say no embedding model was loaded):

```sh
OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models \
  /tmp/longmemeval-bench/bin/openlore-bench longmemeval \
  --openlore /tmp/longmemeval-bench/bin/openlore-v2 \
  --dataset /tmp/opencode/longmemeval-inspect/longmemeval_s_cleaned_subset30.json \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --engine-label lexical-v2 --engine-commit 61c04791699452062634884971cf5867db66e8d2 \
  --lexical-only --work-dir /tmp/longmemeval-bench/work-lexical-v2 \
  --out-json internal/bench/longmemeval/reports/longmemeval-lexical-v2.json \
  --out-md internal/bench/longmemeval/reports/longmemeval-lexical-v2.md
```

The two engine runs are never parallelized on this 2-core host.

Tokenizer assets are not committed; the pinned Qwen3-0.6B `tokenizer.json`
has SHA-256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`.

## Tests

```sh
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go test -count=1 ./internal/bench/longmemeval ./cmd/openlore-bench
```

Deterministic stub tests cover the fixed-subset selection rule, frozen subset
verification, dataset SHA/shape validation, per-question isolated DBs,
read-back verification, complete-evidence/ranking aggregation and report
rendering. Real dataset/model tests are gated behind
`OPENLORE_BENCH_LONGMEVAL=1` and skipped by default.
