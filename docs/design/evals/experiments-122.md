# Item 122 — re-test of discarded packages (A, B, C)

Status: complete (measured 2026-12-28). Pre-registered rules: `docs/design/evals/contract.md` § "122 — re-test of discarded packages" and owner decision D6. This document records setup, measurements, verdicts and caveats. It does not modify the contract, the canonical table, existing reports, or existing HISTORY rows; new reports are immutable files and `internal/evals/reports/evals-v3/HISTORY.md` received four append-only rows. **No package was adopted:** A = discard (no-op again), B = reject, C = discard (fails condition 3; D6 guardrail also fires).

## Setup and provenance

- **Base commit:** `3e63250a65c1f7ef7250dc4e885f890a45640143` (`3e63250`) for baseline and every variant.
- **`evals@v3` harness overlay:** scratch commit `058300ff0980aa572ed650eda7b71a40494e9852` (`git checkout a3a7f10 -- internal/evals cmd/openlore-evals` on top of `3e63250`; no engine files changed). Every `evals@v3` report shows `openlore_commit` = the variant/overlay commit and `openlore_dirty: false` (`openlore_dirty` checks tracked changes only, per `internal/evals/README.md`, so untracked scratch files such as B's frozen query file do not mark a run dirty). LoCoMo v2 reports record only `openlore_binary_sha256` and `openlore_version: openlore dev` (no commit/dirty field); LongMemEval reports carry the harness-supplied `engine_commit` (baseline `3e63250`, C `fc25b2d`; no dirty field); the binaries themselves report only `openlore dev`. The Commit column in the binary table below is scratch build provenance, not a binary-embedded VCS revision stamp.
- **Scratch repo and branches:** `/tmp/opencode/item122/repo`; `exp/base` (`058300f`), `exp/a` (`83a186f`), `exp/b` (`8ca99d4`), `exp/c` (`fc25b2d`). Variant source is scratch only; only reports, patches and this document are committed to the deliverable branch.
- **Embedder / config:** granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2`, file `onnx/model.onnx`, dim 384, ONNX sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`; same config/arguments for all variants. Env: `CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models TMPDIR=/tmp/opencode XDG_CACHE_HOME=/tmp/opencode`. Cached data only, $0, heavy suites run sequentially.
- **Tokenizer:** Qwen/Qwen3-0.6B revision `c1899de289a04d12100db370d81485cdf75e47ca`, `tokenizer.json` sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`.
- **Datasets (all verified by sha256):**
  - LoCoMo `locomo10.json` sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`, 2,805,274 bytes, `snap-research/locomo` @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`.
  - `evals@v3`: 180 cases (133 ranking), dataset sha256 `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211`, manifest sha256 `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`.
  - LongMemEval subset30: `longmemeval_s_cleaned_subset30.json`, 16,071,814 bytes, sha256 `a424bb884bc4e14d39ab49afb8a76e2e2a0d98a4192a72f328e3112ddbac76ae`, rebuilt deterministically from the verified full source (`d6f21ea9d60a0d56f34a05b609c79c88a451d2ae03597821ea3d5a9678c3a442`) with the frozen selection rule in `internal/bench/longmemeval/README.md`. The full source itself is not loaded by the harness because an out-of-subset question has empty turn content (`question 79`, `dd2973ad`, session 12 turn 8); the full file is used only to rebuild the pinned subset, whose sha256 matches the pinned value.
- **Binaries (sha256):**

  | Binary | Commit | sha256 |
  | --- | --- | --- |
  | `openlore-base` | `3e63250` (+ overlay `058300f`) | `37070014cb0ba2296aeb1328116cf60eec525c4d1b29012c37277e7e91114fe3` |
  | `openlore-a` | `83a186f6e8cc986157044f77d2c59b13e8b826e7` | `84096aeaf303cc20a70cb80c29bf3910cddb2fad44609351ec108d1f97af3060` |
  | `openlore-b` | `8ca99d4bee24eecc8404c01b47019c9ee1f3de64` | `99de4915fe62e580654e23f48c5d5b4cf0f512b8ba8d77f9f7bbdc2cda3384d0` |
  | `openlore-c` | `fc25b2dfe5b12eb7679d7e5c2b6b25b2b6e16540` | `d9986a79d91aac95204ff849ad7d93890762e3d47e2f267631ea3772eacc5806` |
  | `openlore-evals-base` | `058300f` | `e8bae8c8ce2d8042564880f66af19ac6e22a51ed3b489d3bb69c686341f06c97` |
  | `openlore-evals-a` | `83a186f` | `f557b9c2f1b00ac73c443405cfa40cd8e49ebc75169d2cd4e324b9a18eafb0bd` |
  | `openlore-evals-b` | `8ca99d4` | `881459aeb0c1a8d8568031c67a461e6400e02429f522eeda998760965722b790` |
  | `openlore-evals-c` | `fc25b2d` | `be4fee99d87cc6441aee4b6053d09ec504e6f6bc0ce8d89510094c94bc8d1f3d` |
  | `openlore-bench` (harness) | — | `e76f9a1cc06778e8c3605d3007409ac37f6309d78ec5de37c6e4a0c33614aec2` |

- **Patches:** `docs/design/evals/patches/122-{a,b,c}.patch`; each applies cleanly to `3e63250` (dry-run verified):
  - A: `122-a.patch` sha256 `101e4384e8071948631fd8cc522c3368300888d07f67638827c7ca66ae4a58a0`; port of discarded `abba263` (with `522ae45` parent) full-match-first reservation onto `3e63250`, plus `internal/infra/sqlite/memory_reserve_test.go`. Touches `fts_query.go`, `memory_service.go`.
  - B: `122-b.patch` sha256 `a91ba69e124ccc39a530a3272ea0c5f938316cd17186a9b7e210f2787adaed5b`; port of `b8f3c6f` + `522ae45` `memory_search` keyword tool text and README/SKILL mirrors onto `3e63250` (no engine change). Anchor consumed the frozen query-writer file `locomo-v2-ab-queries-upstage-solar-mini-4-5-free.json` (sha256 `1ae68c1c3f999f5e537a19bd88bc82b7eda4e231604fea345f3a1b120289b328`, 1540 entries) as an untracked scratch file. No frozen `evals@v3` query-writer file exists, so `evals@v3` ran raw dataset queries and did not exercise B's tool text.
  - C: `122-c.patch` sha256 `e7ed980876958b6c7049639743c5afb38c7aa9ba951a025adcf0db39f7be1397`; port of `discarded/openlore-fts5-v3` @ `b4213d1` (`a2fd551`, `e6d5dd6` commits) onto `3e63250`: FTS5 v3 query/stemming, migration `0002_fts_stem.sql`, neighbor expansion, plus provenance-aware filtering in `loadNeighborItem`/`expandNeighbors` using the base `memoryTimeFilter` and status/validity gates. It is a measurement port, not a deliverable; see caveats (scratch sqlite tests).

## Pre-registered rules and MDE

- `MDE = max(0.02, measured noise floor)` across the 2 repeats of that suite/run. All repeats in both main suites produced identical quality metrics, so the measured quality noise floor is 0 and **MDE = 2.0 pp**.
- `evals@v3` acceptance rule: `ΔMRR` or `ΔR@10` overall ≥ +2 pp; deterministic noise floor 0.
- A: accept if it improves ≥ MDE on ≥ 1 of anchor / `evals@v3`, without ≥ MDE regression on the other suite or in `evals@v3` gates; **discard if no-op again**.
- B: accept only if hard gates pass and `evals@v3` has no ≥ MDE regression, anchor does not regress and improves ≥ MDE, and `evals@v3` improves ≥ MDE with no ≥ MDE regression; else reject. Published tool text is a contract change; adoption would require native review + owner approval.
- C: accept if (1) all `evals@v3` hard gates hold — 0 leaks and no regression in lineage/`as_of`/isolation; (2) anchor improves ≥ MDE without regression; (3) `evals@v3` improves ≥ MDE and none regresses ≥ MDE on the anchor or `evals@v3`; (4) D6 LongMemEval subset30 diagnostic guardrail does not drop > 10 pp vs main (if it fires, adoption is blocked and goes to the owner; if the rest passes, verdict `gate-only`).

## Anchor — LoCoMo v2 + granite fp32

Baseline reproduction: both baseline repeats match the committed anchor report (`locomo-retrieval-v2-embedding-granite-97m-r2-fp32`, binary `c85f134b…`, generated `2026-12-25T01:48:40Z`) exactly on complete-evidence and ranking; the rebuild at `3e63250` has binary `37070014…`.

| Variant | Repeat | CE five / short / long (hits of 1531) | CE five / short / long (%) | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Baseline | r1 | 538 / 723 / 907 | 35.1404 / 47.2240 / 59.2423 | 0.185663 | 0.320407 | 0.484039 | 0.300032 | 0.332389 |
| Baseline | r2 | 538 / 723 / 907 | 35.1404 / 47.2240 / 59.2423 | 0.185663 | 0.320407 | 0.484039 | 0.300032 | 0.332389 |
| A | r1 | 538 / 723 / 907 | 35.1404 / 47.2240 / 59.2423 | 0.185663 | 0.320407 | 0.484039 | 0.300032 | 0.332389 |
| A | r2 | 538 / 723 / 907 | 35.1404 / 47.2240 / 59.2423 | 0.185663 | 0.320407 | 0.484039 | 0.300032 | 0.332389 |
| B | r1 | 495 / 665 / 866 | 32.3318 / 43.4357 / 56.5643 | 0.166620 | 0.301360 | 0.430569 | 0.279321 | 0.303066 |
| B | r2 | 495 / 665 / 866 | 32.3318 / 43.4357 / 56.5643 | 0.166620 | 0.301360 | 0.430569 | 0.279321 | 0.303066 |
| C | r1 | 639 / 837 / 1062 | 41.7374 / 54.6702 / 69.3664 | 0.186379 | 0.369672 | 0.567808 | 0.330095 | 0.372643 |
| C | r2 | 639 / 837 / 1062 | 41.7374 / 54.6702 / 69.3664 | 0.186379 | 0.369672 | 0.567808 | 0.330095 | 0.372643 |

Deltas vs baseline (identical in both repeats; pp = percentage points):

| Variant | CE five | CE short | CE long | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | 0 hits, 0.00 | 0 hits, 0.00 | 0 hits, 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 |
| B | −43, −2.81 | −58, −3.79 | −41, −2.68 | −1.90 | −1.90 | −5.35 | −2.07 | −2.93 |
| C | +101, +6.60 | +114, +7.45 | +155, +10.12 | +0.07 | +4.93 | +8.38 | +3.01 | +4.03 |

Runtime/resource/latency (host-load dependent; quality deterministic):

| Variant | Runtime r1 / r2 (s) | Ingest turns/s r1 / r2 | Peak RSS r1 / r2 (MiB) | Search p50 / p95 r1 (ms) | Search p50 / p95 r2 (ms) | Query mode |
| --- | --- | --- | --- | --- | --- | --- |
| Baseline | 1500.51 / 1505.11 | 4.57 / 4.54 | 1652.9 / 1681.8 | 115.997 / 173.701 | 115.634 / 183.884 | raw-question |
| A | 1474.07 / 1531.69 | 4.64 / 4.49 | 1655.0 / 1669.2 | 115.996 / 169.758 | 117.463 / 209.350 | raw-question |
| B | 2254.15 / 1967.03 | 2.93 / 3.32 | 1522.5 / 1661.9 | 92.923 / 281.472 | 82.951 / 194.090 | frozen-json (upstage/solar-mini-4-5-free) |
| C | 1814.95 / 1449.97 | 3.82 / 4.78 | 1649.9 / 1653.4 | 138.393 / 254.238 | 124.987 / 173.121 | raw-question |

LoCoMo v2 reports do not record delivered-context token statistics (no such field exists in the report JSON or MD; `canonical-table.md` marks its token columns `n/a`, an advisory gap), and no value is invented. B's anchor is the mandated frozen-keyword query set; baseline/A/C use raw questions.

## `evals@v3` — systems B and C

### Baseline caveat (pre-existing at the pre-registered base)

At literal base `3e63250` (plus harness overlay `058300f`), system C reproduces the pre-fix dry-run `evals@v3-20261226T1615Z-b5a3402`: R@1 0.7293 / R@3 0.7669 / R@10 0.7970 / MRR 0.7518 / nDCG@10 0.7627 and `as_of_accuracy` 0.625 (20/32 < 0.95). The committed final baseline `evals@v3-20261228T1431Z-457bf87` contains the later hybrid `as_of` fix `41f19e3` (C R@1 0.820 / R@3 0.857 / R@10 0.887 / MRR 0.842 / nDCG@10 0.853, `as_of` 1.000) which is not in `3e63250`. System B matches the final baseline exactly. This `as_of` 0.625 is a pre-existing base gate failure, not caused by any variant; variants are judged relative to the measured baseline and none improves `as_of`.

### Metrics (180 cases, 133 ranking; 2 repeats each, repeats identical)

| Variant (commit) | System | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| Baseline (`058300f`) | B | 0.383459 | 0.781955 | 0.864662 | 0.565924 | 0.640779 |
| Baseline (`058300f`) | C | 0.729323 | 0.766917 | 0.796992 | 0.751826 | 0.762654 |
| A (`83a186f`) | B | 0.383459 | 0.781955 | 0.864662 | 0.565924 | 0.640779 |
| A (`83a186f`) | C | 0.729323 | 0.766917 | 0.796992 | 0.751826 | 0.762654 |
| B (`8ca99d4`) | B | 0.383459 | 0.781955 | 0.864662 | 0.565924 | 0.640779 |
| B (`8ca99d4`) | C | 0.729323 | 0.766917 | 0.796992 | 0.751826 | 0.762654 |
| C (`fc25b2d`) | B | 0.172932 | 0.759398 | 0.864662 | 0.444996 | 0.550688 |
| C (`fc25b2d`) | C | 0.706767 | 0.766917 | 0.804511 | 0.739295 | 0.755039 |

Deltas vs measured baseline (pp):

| Variant | System | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| A | B / C | 0.00 / 0.00 | 0.00 / 0.00 | 0.00 / 0.00 | 0.00 / 0.00 | 0.00 / 0.00 |
| B | B / C | 0.00 / 0.00 | 0.00 / 0.00 | 0.00 / 0.00 | 0.00 / 0.00 | 0.00 / 0.00 |
| C | B | −21.05 | −2.26 | 0.00 | −12.09 | −9.01 |
| C | C | −2.26 | 0.00 | +0.75 | −1.25 | −0.76 |

Gates and determinism:

- Baseline, A, B: B/C `leaks=0`, `expired_or_future_leaks=0`, `superseded_leaks=0`, `isolation_violations=0`, `abstention_leaks=0`, `context_budget_violations=0/20`, lineage 11/11; B `as_of` 1.000 (32/32), C `as_of` 0.625 (20/32); all `determinism.repeats=2, identical=true`.
- C: all gate counters 0/20, lineage 11/11; B `as_of` 1.000, C `as_of` 0.625 (same as measured baseline); `determinism.repeats=2, identical=true`.
- C's system-C per-set differences vs baseline (pp): ≥ MDE regressions in `temporal` (R@1 −6.67, MRR −3.89, nDCG −2.90) and `updates-lineage` (R@1 −6.67, MRR −3.33, nDCG −2.46); gains in `retrieval-core` (R@1 +2.70, R@10 +2.70 ≥ MDE; MRR +1.80, nDCG +1.96 below MDE); sub-MDE changes in `efficiency-context` (MRR −1.19, nDCG −0.94); `isolation-scope` unchanged.
- C's system-C per-category differences vs baseline (pp): ≥ MDE regressions in `procedencia` (R@1 −5.41, MRR −2.70; nDCG −1.99 below MDE) and `temporal_contradiccion` (R@1 −6.67, MRR −3.89, nDCG −2.90). Category gains include `continuidad` R@1 +14.29, MRR +4.76, nDCG +3.40 and `detalles_exactos` R@10 +20.00, MRR +3.33, nDCG +7.12. Language `en`: R@1 −3.08, MRR −1.79, nDCG −0.99. C system-B regressions are across the board (R@1 −21.05, MRR −12.09, nDCG −9.01).

Speed/tokens/RSS (per run; all cost US$0; determinism repeats identical):

| Variant | Runtime (s) | Ingest (items/s; s / 21564 items) | Peak RSS (MiB) | Search p50/p95 B (ms) | Search p50/p95 C (ms) | Tokens/query mean/p50/p95 B | Tokens/query mean/p50/p95 C |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Baseline | 716.70 | 33.31; 647.37 | 1718.1 | 4.757 / 9.949 | 156.523 / 207.739 | 172.2 / 215 / 329 | 184.5 / 219 / 326 |
| A | 875.83 | 27.40; 787.02 | 1212.6 | 6.399 / 12.062 | 176.528 / 322.818 | 172.2 / 215 / 329 | 184.5 / 219 / 326 |
| B | 984.71 | 24.18; 891.85 | 1251.5 | 5.228 / 14.493 | 217.940 / 407.434 | 172.2 / 215 / 329 | 184.5 / 219 / 326 |
| C | 696.21 | 34.23; 630.01 | 1719.3 | 4.088 / 8.534 | 149.937 / 200.049 | 172.2 / 214 / 329 | 185.0 / 218 / 329 |

## D6 — LongMemEval subset30 diagnostic guardrail

`internal/bench/longmemeval/README.md` states the hybrid subset30 path (~5 h/run) is no longer a gate and the lexical-only variant (~4 min/run) remains the cheap retained sanity check, so the guardrail was measured in **lexical-only** mode on the same frozen subset30 (sha256 `a424bb88…`) for baseline (`3e63250`) and C (`fc25b2d`), each with 2 repeats. Historical hybrid subset30 reports remain immutable context only and were not rerun (C hybrid would be ~5 h+).

RSS is the harness process max RSS from `/usr/bin/time -v` (the LongMemEval report JSON does not store RSS); runtime and latency are from the report metadata.

| Run | Repeat | CE five / short / long (hits of 30) | CE percentages | R@1 | R@3 | R@10 | MRR | nDCG@10 | Runtime (s) | RSS (MiB) | Search p50 / p95 (ms) |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Baseline lexical | r1 | 19 / 12 / 19 | 63.33 / 40.00 / 63.33 | 0.6417 | 0.8500 | 0.9417 | 0.9037 | 0.8887 | 39.06 | 93.3 | 9.991 / 20.929 |
| Baseline lexical | r2 | 19 / 12 / 19 | 63.33 / 40.00 / 63.33 | 0.6417 | 0.8500 | 0.9417 | 0.9037 | 0.8887 | 36.31 | 94.0 | 10.460 / 20.156 |
| C lexical | r1 | 18 / 10 / 15 | 60.00 / 33.33 / 50.00 | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 | 42.28 | 94.5 | 18.888 / 25.590 |
| C lexical | r2 | 18 / 10 / 15 | 60.00 / 33.33 / 50.00 | 0.6917 | 0.8750 | 0.9833 | 0.9500 | 0.9407 | 39.13 | 95.8 | 18.153 / 27.630 |

C − baseline (both repeats): five −1 hit (−3.33 pp), short −2 hits (−6.67 pp), **long −4 hits (−13.33 pp)**; ranking R@1 +5.00 pp, R@3 +2.50 pp, R@10 +4.17 pp, MRR +4.63 pp, nDCG@10 +5.19 pp. By question type, CE long losses: `knowledge-update` −2, `multi-session` −1, `single-session-preference` −1; `single-session-user`, `single-session-assistant`, `temporal-reasoning` unchanged. **D6 guardrail fires** on the long complete-evidence cutoff (−13.33 pp > 10 pp); five/short are below 10 pp and ranking does not drop. C already fails `evals@v3` condition 3, so the diagnostic veto does not change the disposition; if it had passed the rest, this would require the owner decision / `gate-only` path.

Historical hybrid context (not a gate, not rerun, from committed reports; **confounded, not used for the D6 decision**): main granite fp32 hybrid `longmemeval-retrieval-granite-fp32` CE 17/10/18 with ranking 0.6417/0.9000/0.9750/0.9150/0.9207; historical `b4213d1` hybrid `longmemeval-retrieval-v3` CE 16/8/15 with ranking 0.6417/0.9333/0.9917/0.9178/0.9297, but that report used the e5-small embedder (`intfloat/multilingual-e5-small`), not granite fp32. Its CE long difference vs granite fp32 of −10.00 pp (five −3.33 pp, short −6.67 pp; ranking non-negative/slight gain) is therefore embedder- and mode-confounded (e5-small hybrid vs granite fp32 hybrid vs the lexical-only guardrail) and cannot ground the guardrail. The D6 guardrail decision rests only on the measured lexical-only comparison above (granite baseline vs C on base `3e63250`: long CE 63.33→50.00 = −13.33 pp > 10 pp, fires).

## Verdicts against pre-registered rules

- **A — discard.** Exact no-op again: `evals@v3` all metrics, sets/categories/languages, gates and determinism identical to baseline; anchor LoCoMo exact no-op across both repeats. Rule: discard if no-op again.
- **B — reject.** Anchor LoCoMo regresses ≥ MDE on CE five/short/long (−2.81/−3.79/−2.68 pp) and on R@10/MRR/nDCG (−5.35/−2.07/−2.93 pp); R@1 and R@3 are −1.90 pp each, below the 2.0 pp MDE. `evals@v3` is a no-op (raw dataset queries; no frozen `evals@v3` query-writer file, so tool text is not exercised). Condition 2 fails (anchor does not improve and regresses) and condition 3 fails (`evals@v3` no-op); not adopted. Risk note retained: changing published tool text is a contract change and would need native review + owner approval if ever adopted.
- **C — discard (not accepted).** Condition 2 passes strongly (anchor CE 639/837/1062 vs 538/723/907; ranking gains with no regression). Condition 1: all hard-gate counters 0, lineage 11/11, `as_of` 0.625 unchanged vs measured base (absolute failure pre-existing vs final `457bf87`); no regression. Condition 3 fails: neither ΔMRR (−1.25 pp) nor ΔR@10 (+0.75 pp) reaches +2 pp; overall R@1 regresses −2.26 pp and system B regresses −21.05 pp R@1 / −12.09 pp MRR / −9.01 pp nDCG; per-set/category regressions exceed 2 pp (`temporal`, `updates-lineage`, `procedencia`, `temporal_contradiccion`). Condition 4: D6 guardrail fires on long CE −13.33 pp. No `enter` row; canonical table unchanged.

## Deliverable files (immutable reports and evidence)

- `internal/bench/locomo/reports/locomo-retrieval-v2-122-{baseline,a,b,c}-r{1,2}.{json,md}` — 16 new files, copied byte-for-byte from runs.
- `internal/evals/reports/evals-v3/evals@v3-20261228T1835Z-058300f.{json,md}`, `evals@v3-20261228T1938Z-83a186f.{json,md}`, `evals@v3-20261228T2103Z-8ca99d4.{json,md}`, `evals@v3-20261228T2214Z-fc25b2d.{json,md}` — 8 new files; `HISTORY.md` extended by 4 append-only rows.
- `internal/bench/longmemeval/reports/longmemeval-lexical-122-{baseline,baseline-r2,c,c-r2}.{json,md}` — 8 new files.
- `docs/design/evals/patches/122-{a,b,c}.patch` — exact variant patches relative to `3e63250`.
- `docs/design/evals/experiments-122.md` — this record.
- Existing reports, existing HISTORY rows, `contract.md` and `canonical-table.md` were not modified.

## Caveats

- **Pre-registered base vs final baseline:** `evals@v3` baseline at literal `3e63250` is the pre-fix quality (`as_of` 0.625); the later `41f19e3` hybrid `as_of` fix is absent by construction. This is reported as a pre-existing base gate failure; no variant was tuned to hide it.
- **B query mode:** anchor B uses frozen query-writer keywords (solar-mini-4-5-free) while baseline/A/C use raw questions; no frozen `evals@v3` query-writer exists, so B's `evals@v3` run is a no-op. The anchor B quality regression is the measured result of the package under its frozen keywords.
- **Scratch C tests:** scratch variant C was a measurement port, not for merge; `go test -count=1 ./internal/infra/sqlite/` on scratch `exp/c` failed 9 tests tied to legacy FTS/trigger/migration expectations (`TestConcurrentMigrateSameFreshDB`, `TestFTS5TokenizerAndBM25`, `TestFTS5TriggersSyncInsertUpdateDelete`, `TestDeleteMemoryReferencedBySupersedesSucceedsAndNullsReference`, `TestRememberWithoutKindCreatesEventOnly`, `TestDeleteMemoryCascadesTagsEmbeddingsSourcesFTSAndIsolation`, `TestSearchLexicalDedupesMemoryAndSourceEvent`, `TestEventsInsertGetBankIsolationAndFTS`, `TestPurgeExpiredUsesDeletePathAndBankIsolation`). Not fixed because C is discarded; variant code is not committed.
- **Measurement limits:** runtime, ingest rate, RSS and latency vary with host load (the 2-core host ran suites sequentially); quality metrics are identical across repeats. LoCoMo reports have no delivered-token statistics (advisory gap). Raw datasets, model/tokenizer files, caches and scratch work dirs remain outside the repo. Cost US$0 (retrieval-only).
- **D6 mode:** lexical-only (README says hybrid subset30 is no longer a gate and lexical-only is the retained cheap sanity check); hybrid C was not rerun (~5 h+). Historical hybrid comparison is included as context only.
