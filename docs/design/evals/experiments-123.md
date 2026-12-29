# Item 123 — no embedding-model search re-opened: P1 parity + P2 bounded diagnostic

Status: pre-registered (P1/P2 rules, P2 fixed grid and evaluation protocol fixed at
2026-12-28T22:52Z before any P1 or P2 measurement; results appended below after
measurements). Rules: `docs/design/evals/contract.md` § "123 — no embedding-model
search re-opened" and owner decisions D7 (parity tolerance). This document does not
modify the contract, canonical table, prior reports or existing HISTORY rows.

## Pre-registration (fixed before measurement)

### Baseline references and tolerances

- **Anchor `locomo@v2` + granite fp32 baseline report:**
  `internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.{json,md}`
  (generated `2026-12-25T01:48:40Z`, binary sha256
  `c85f134bb9b138d053a0746a4bea6ddb22923110994c37e4d7354f537bc7e1ff`; dataset
  `locomo10.json` sha256
  `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`; granite
  fp32 `onnx/model.onnx` dim 384, ONNX sha256
  `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`).
- **`evals@v3` baseline report:**
  `internal/evals/reports/evals-v3/evals@v3-20261228T1431Z-457bf87.{json,md}`
  (generated `2026-12-28T14:31:57Z`, engine commit
  `457bf87e8dc64d37cda0e3ca620b21326006c600`, dataset sha256
  `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211`, manifest
  sha256 `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`).
- **MDE:** `max(0.02, measured noise floor across the 2 repeats of that suite/run)`.
  Quality is compared in percentage points (pp); `evals@v3` keeps its pre-registered
  acceptance rule (`ΔMRR` or `ΔRecall@10` overall >= +2 pp; deterministic noise floor 0).
- **P1 parity rule (D7):** across the anchor and `evals@v3`, 2 repeats each, current
  engine/default hybrid (granite fp32) vs registered baseline: PASS iff no quality
  metric regresses >= MDE, search p50 and runtime are <= +10% vs baseline, and peak
  RSS is <= +15% vs baseline. Exceeding any tolerance is FAIL; the canonical row does
  not advance. `gate-only` suites are diagnostic only and not criteria.
- **P2 fixed grid (<= 8 configs, recorded before measuring):** all configs use current
  engine (`e252276`) + one scratch patch/flag, granite fp32, cached datasets, CPU,
  US$0. Baseline reference is the default hybrid current-engine P1 run.

| ID | Hypothesis | Lever | Scratch patch / flag | Exact definition |
| --- | --- | --- | --- | --- |
| `H1-L` | H1 | lexical-only | engine default + `--lexical-only` (LoCoMo) / evals@v3 system B | no embedding model loaded; FTS5 BM25 lexical path only |
| `H1-D` | H1 | dense-only | `docs/design/evals/patches/123-h1-dense-only.patch` | hybrid bank: memory `Store.Search` uses only the semantic branch (cosine order, no lexical branch, no full-match reservation); KB `Store.SearchKB` uses only the semantic branch; when no active embedding is configured the original lexical path is unchanged (system B stays lexical baseline) |
| `H2-K20` | H2 | RRF rank constant | `docs/design/evals/patches/123-h2-rrf-k20.patch` | RRF rank constant `k=60` -> `20` in memory Search fusion and KB `fuseKBRanks` (weights 1.0/1.0) |
| `H2-SW2` | H2 | semantic weight | `docs/design/evals/patches/123-h2-sem-weight2.patch` | RRF branch weights lexical 1.0, semantic 2.0 in memory Search fusion and KB `fuseKBRanks` (k=60) |
| `H2-LW2` | H2 | lexical weight | `docs/design/evals/patches/123-h2-lex-weight2.patch` | RRF branch weights lexical 2.0, semantic 1.0 in memory Search fusion and KB `fuseKBRanks` (k=60) |
| `H2-T35` | H2 | semantic score threshold | `docs/design/evals/patches/123-h2-sem-threshold035.patch` | drop semantic candidates with cosine dot < 0.35 before RRF fusion in memory and KB (lexical unchanged; k=60, weights 1.0/1.0) |
| `H3-KBCTX` | H3 | KB chunk context | `docs/design/evals/patches/123-h3-kb-context.patch` | KB chunk embedding text = document title + chunk heading path + full document content + chunk text (stored chunks/search text unchanged; memory path unchanged) |
| `H3-TR256` | H3 | passage truncation | `docs/design/evals/patches/123-h3-embed-truncate256.patch` | passage embedding input truncated to first 256 Unicode runes before `FormatPassage` (queries and stored/search content unchanged) |

- **P2 evaluation protocol (bounded diagnostic):**
  - Every P2 config is evaluated on `evals@v3` with current engine + patch/flag,
    `-repeat 2`, systems B,C (H1-L on `evals@v3` is system B of the P1 run; its
    lexical-only numbers are the same B column); new immutable reports.
  - Anchor LoCoMo v2 + granite fp32 is run for (a) H1-L (`--lexical-only`, 2 repeats;
    cheap lexical-only diagnostic, subsuming item 89's lexical-only vs hybrid
    comparison together with the P1 hybrid anchor), and (b) each H2/H3 config that is
    an `evals@v3` adoption candidate (improves >= MDE >= 2 pp on at least one
    `evals@v3` C metric with no >= MDE regression on any `evals@v3` metric/group and
    flat hard gates), with 2 repeats. Configs that regress >= MDE anywhere on
    `evals@v3`, or are neutral/non-improving on `evals@v3`, stay diagnostic-only and
    no anchor run is made under this bounded budget. `H3-KBCTX` does not change the
    memory path used by LoCoMo, so its anchor behaviour is identical by construction;
    its adoption test reduces to `evals@v3` (no anchor regression by code path).
  - H1-D dense-only is diagnostic on `evals@v3` only (anchor dense-only not run under
    this bounded budget); H1 lexical-only vs hybrid is compared on both suites.
  - **Adoption rule (H2/H3):** a lever is proposed for adoption only if it improves
    >= MDE vs default hybrid on the anchor or on `evals@v3`, has no >= MDE regression
    anywhere including `evals@v3` (overall/set/category/language as reported), and
    all `evals@v3` hard gates are flat (0 leaks, expired/future 0, superseded 0,
    isolation 0, abstention 0, `as_of` 1.000 >= 0.95, lineage 11/11, context budget
    0/20). Diagnostic-only findings are not adopted; no engine change is committed to
    the deliverable branch.
  - **Budget note:** all runs use cached datasets/models and local CPU; monetary cost
    is US$0. No external benchmark or paid reader is involved and no approved time
    cap is exceeded, so the contract's budget-probe stop is not triggered; actual
    runtime/RSS/p50/p95/tokens/cost are recorded in each report and this document.

## Setup and provenance

- **Worktree / branch:** `/home/erickdevup/orca/workspaces/openlore/openlore-item123`,
  branch `erickdevup/item123-parity`, based on `origin/main` =
  `e2522763384c69183c8e664fb46bde2ae5178c43` (`e252276`, includes item 122
  merge and amended contract PR #17). Deliverable branch engine code is
  byte-identical to `e252276` / `457bf87` (no product engine changes; experiment
  variants live only in scratch commits/patches).
- **Pre-registration:** copied before any measurement to
  `/tmp/opencode/item123/preregistration.md`, sha256
  `109e92abe7d56f3c596c27ec7705c8cd1500b6e87a67cb4c2286f7afa9ca46be`.
- **Scratch repo:** `/tmp/opencode/item123/repo` (local clone of the worktree);
  branches `exp/base` (`e252276`) and `exp/<config>` for each P2 patch. Variant
  source is scratch only; only reports, patches and this document are committed
  to the deliverable branch.
- **Embedder / config:** granite fp32
  `ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`, dim 384,
  ONNX sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`;
  same config/arguments for every run. Env: `CGO_ENABLED=0 GOMAXPROCS=2
  GOPROXY=off OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models
  TMPDIR=/tmp/opencode XDG_CACHE_HOME=/tmp/opencode`. Cached datasets/models
  only, CPU, US$0; suites run sequentially.
- **Datasets (sha256 verified):** LoCoMo `locomo10.json` sha256
  `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`
  (2,805,274 bytes); `evals@v3` dataset sha256
  `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211`, manifest
  sha256 `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`.
  Tokenizer Qwen/Qwen3-0.6B `tokenizer.json` sha256
  `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`.
- **Binaries (sha256):**
  - current main engine binary `openlore` (commit `e252276`):
    `8929ab172c587ce619b613e505171b8ecb2de67762389a1d8f322ebbf2b38e7a`;
    harness `openlore-bench`: `1359d956f617eec92e660be7d5585d04d573e637d97961dd94629bb647780999`;
    `openlore-evals`: `34afef7a9cec4cb2c45c8b1211e8f67ca6705c6d0ffffe80a5390ddd64a3fe3f`.
  - P2 scratch binaries built per branch commit (`exp/<config>` in scratch repo);
    commits: `h1-dense-only` `048c346`, `h2-rrf-k20` `4dbd9e2`,
    `h2-sem-weight2` `7ee4bb3`, `h2-lex-weight2` `a3073ba`,
    `h2-sem-threshold035` `2d7a0f3`, `h3-kb-context` `329f351`,
    `h3-embed-truncate256` `443a5ee`.
- **Patches:** `docs/design/evals/patches/123-*.patch` (sha256 recorded below);
  all apply cleanly to `e252276` (`git apply --check` verified).
- **Budget probe:** not triggered: local cached CPU runs, US$0, no external
  benchmark/paid reader and no approved time cap exceeded; all reports record
  actual runtime/RSS/p50/p95/tokens/cost.

## P1 results

### Baseline reproduction and noise floor

- **Anchor baseline report:** `locomo-retrieval-v2-embedding-granite-97m-r2-fp32`
  (generated `2026-12-25T01:48:40Z`, binary `c85f134b…`): CE five/short/long
  `538 / 723 / 907` = `35.1404 / 47.2240 / 59.2423%`; ranking R@1 `0.185663`,
  R@3 `0.320407`, R@10 `0.484039`, MRR `0.300032`, nDCG@10 `0.332389`;
  runtime `1898.14 s`; peak RSS `1662.01 MiB`; search p50 `132.331 ms`, p95
  `256.587 ms`; ingest `3.60 turns/s`.
- **`evals@v3` baseline report (`457bf87`):** B R@1 `0.383459` / R@3 `0.781955`
  / R@10 `0.864662` / MRR `0.565924` / nDCG@10 `0.640779`; C R@1 `0.819549` /
  R@3 `0.857143` / R@10 `0.887218` / MRR `0.842052` / nDCG@10 `0.852880`;
  runtime `2038.67 s`; peak RSS `1165.5 MiB`; p50/p95 B `13.059/42.706 ms`, C
  `369.173/773.288 ms`; ingest `11.70 items/s`; gates all 0, `as_of` 1.000
  (32/32), lineage 11/11, context budget 0/20, tokens B `172.2/215/329`, C
  `184.9/220/326`; determinism 2 repeats identical.
- **P1 runs:** anchor LoCoMo v2 `locomo-retrieval-v2-123-p1-r1/r2` (2 repeats);
  `evals@v3` `evals@v3-20261228T2343Z-e252276` (`-repeat 2`, B and C). Quality
  noise floor measured across the 2 repeats: 0 (deterministic identical repeats
  on both suites and on baseline), so **MDE = max(0.02, 0) = 2.0 pp**.

### Anchor LoCoMo v2 — P1 current engine vs baseline

| Metric | Baseline | P1 r1 | P1 r2 | Delta r1 / r2 | Tolerance | Result |
| --- | --- | --- | --- | --- | --- | --- |
| CE five hits (%) | 538 (35.1404) | 538 (35.1404) | 538 (35.1404) | 0 / 0.00 pp | no regression >= 2.0 pp | PASS |
| CE short hits (%) | 723 (47.2240) | 723 (47.2240) | 723 (47.2240) | 0 / 0.00 pp | no regression >= 2.0 pp | PASS |
| CE long hits (%) | 907 (59.2423) | 907 (59.2423) | 907 (59.2423) | 0 / 0.00 pp | no regression >= 2.0 pp | PASS |
| R@1 / R@3 / R@10 | 0.185663 / 0.320407 / 0.484039 | identical | identical | 0.00 / 0.00 / 0.00 pp | no regression >= 2.0 pp | PASS |
| MRR / nDCG@10 | 0.300032 / 0.332389 | identical | identical | 0.00 / 0.00 pp | no regression >= 2.0 pp | PASS |
| Runtime | 1898.14 s | 1505.61 s | 1488.82 s | −20.68% / −21.56% | <= +10% | PASS |
| Search p50 / p95 | 132.331 / 256.587 ms | 118.158 / 176.874 ms | 117.205 / 172.674 ms | p50 −10.71% / −11.43% | p50 <= +10% | PASS |
| Peak RSS | 1662.01 MiB | 1655.98 MiB | 1665.44 MiB | −0.36% / +0.21% | <= +15% | PASS |
| Ingest rate | 3.60 turns/s | 4.55 / 4.59 turns/s | — | +26.5% / +27.6% | — | — |

### `evals@v3` — P1 current engine vs baseline (2 repeats, deterministic identical)

| Metric | Baseline | P1 (both repeats identical) | Delta | Tolerance | Result |
| --- | --- | --- | --- | --- | --- |
| B R@1 / R@3 / R@10 | 0.383459 / 0.781955 / 0.864662 | identical | 0.00 pp | no regression >= 2.0 pp | PASS |
| B MRR / nDCG@10 | 0.565924 / 0.640779 | identical | 0.00 pp | no regression >= 2.0 pp | PASS |
| C R@1 / R@3 / R@10 | 0.819549 / 0.857143 / 0.887218 | identical | 0.00 pp | no regression >= 2.0 pp | PASS |
| C MRR / nDCG@10 | 0.842052 / 0.852880 | identical | 0.00 pp | no regression >= 2.0 pp | PASS |
| Hard gates | all 0; `as_of` 1.000; lineage 11/11; ctx budget 0/20 | identical | flat | flat | PASS |
| Runtime | 2038.67 s | 751.09 s | −63.16% | <= +10% | PASS |
| Search p50 B / C | 13.059 / 369.173 ms | 6.110 / 159.311 ms | −53.2% / −56.8% | p50 <= +10% | PASS |
| Search p95 B / C | 42.706 / 773.288 ms | 11.806 / 215.639 ms | −72.4% / −72.1% | — | — |
| Peak RSS | 1165.5 MiB | 1727.84 MiB | **+48.24%** | <= +15% | **FAIL** |
| Ingest rate | 11.70 items/s | 31.71 items/s | +171% | — | — |
| Tokens/query B (mean/p50/p95) | 172.2 / 215 / 329 | 172.25 / 215 / 329 | identical | — | — |
| Tokens/query C (mean/p50/p95) | 184.9 / 220 / 326 | 184.9 / 220 / 326 | identical | — | — |

### P1 verdict (D7)

- **Quality parity: PASS** on both suites (all metrics identical to baseline,
  deltas 0.00 pp; noise floor 0, MDE 2.0 pp; all `evals@v3` hard gates flat).
- **Resource parity: FAIL on `evals@v3` peak RSS.** Search p50 and runtime are
  within the +10% ceiling on both suites (anchor −20.7%/−21.6% runtime, p50
  −10.7%/−11.4%; `evals@v3` −63.2% runtime, p50 −56.8% vs C baseline) and anchor
  peak RSS is within +15% (−0.36%/+0.21%). But `evals@v3` peak RSS is
  **1727.84 MiB vs baseline 1165.5 MiB = +48.24% > +15%**.
- **Overall P1 verdict: FAIL** under the pre-registered D7 rule. The canonical
  row does not advance (canonical table untouched). Regression issue opened:
  https://github.com/erickDevUp/openlore/issues/19 for the measured peak RSS
  tolerance breach on `evals@v3`. Product-engine Go code is
  identical to the `457bf87` baseline commit (no product-engine Go diff between
  `457bf87` and `e252276`; the only Go diff in that range is the unrelated new
  `internal/bench/locomoconv` benchmark harness from PR #12, so measured
  behavior is unaffected); the same host also measured prior `evals@v3` runs at
  1718.1 MiB (`058300f`), 1212.6 MiB (`83a186f`), 1251.5 MiB (`8ca99d4`) and
  1719.3 MiB (`fc25b2d`), so the RSS spread appears measurement/runtime-GC
  sensitive rather than a code change, but under the pre-registered rule the
  measured run exceeds tolerance and blocks rollover pending owner/CI
  investigation.

### Anchor materialized reports (P1)

- `internal/bench/locomo/reports/locomo-retrieval-v2-123-p1-r1.{json,md}`
- `internal/bench/locomo/reports/locomo-retrieval-v2-123-p1-r2.{json,md}`
- `internal/evals/reports/evals-v3/evals@v3-20261228T2343Z-e252276.{json,md}`

## P2 results

### Fixed grid evaluated (stone fixed before runs)

All 8 pre-registered configs are covered: H1-L (lexical-only), H1-D
(dense-only), H2-K20, H2-SW2, H2-LW2, H2-T35, H3-KBCTX, H3-TR256. Every P2
`evals@v3` run used `-repeat 2`, systems B,C, and produced two identical
repeats (quality/gate determinism true; B metrics identical to baseline for
every patch because B has no active embedder). MDE = 2.0 pp (noise floor 0 on
both suites; baseline and P1 repeats identical).

### `evals@v3` — P2 configs vs default hybrid (current engine, system C)

| Config | R@1 | R@3 | R@10 | MRR | nDCG@10 | Δ R@1 | Δ R@3 | Δ R@10 | Δ MRR | Δ nDCG | Hard gates | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Default hybrid (P1) | 0.8195 | 0.8571 | 0.8872 | 0.8421 | 0.8529 | — | — | — | — | — | 0 leaks; `as_of` 1.000; lineage 11/11; ctx 0/20 | reference |
| H1-L lexical-only (system B) | 0.3835 | 0.7820 | 0.8647 | 0.5659 | 0.6408 | −43.61 | −7.52 | −2.26 | −27.61 | −21.21 | flat | H1 diagnostic: lexical far below hybrid/dense on evals@v3 |
| H1-D dense-only | 0.8421 | 0.9173 | 0.9173 | 0.8797 | 0.8895 | +2.26 | +6.02 | +3.01 | +3.76 | +3.67 | flat | H1 diagnostic only (not an H2/H3 lever); large overall gain but category regressions (procedencia R@1 −5.41/MRR −2.70 pp; updates-lineage R@1 −3.33 pp) |
| H2-K20 (RRF k=20) | 0.8195 | 0.8571 | 0.9098 | 0.8455 | 0.8605 | 0.00 | 0.00 | +2.26 | +0.34 | +0.77 | flat | **adoption candidate** (R@10 +2.26 pp ≥ 2.0; no >= MDE regression anywhere; candidate profile) |
| H2-SW2 (semantic w=2) | 0.7895 | 0.8647 | 0.9173 | 0.8332 | 0.8535 | −3.01 | +0.75 | +3.01 | −0.88 | +0.06 | flat | rejected (overall R@1 −3.01 pp; category/set regressions >= MDE) |
| H2-LW2 (lexical w=2) | 0.4962 | 0.8346 | 0.8647 | 0.6533 | 0.7072 | −32.33 | −2.26 | −2.26 | −18.87 | −14.57 | flat | rejected (broad >= MDE regressions) |
| H2-T35 (semantic cos threshold 0.35) | 0.8195 | 0.8571 | 0.8872 | 0.8421 | 0.8529 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | flat | exact no-op diagnostic |
| H3-KBCTX (KB parent-context embed) | 0.8195 | 0.8571 | 0.8947 | 0.8416 | 0.8541 | 0.00 | 0.00 | +0.75 | −0.05 | +0.12 | flat | diagnostic only (overall +0.75 pp < MDE; KB R@10 +6.67 pp = 1 case; runtime +121%) |
| H3-TR256 (passage truncate 256 runes) | 0.8195 | 0.8571 | 0.8872 | 0.8421 | 0.8529 | 0.00 | 0.00 | 0.00 | 0.00 | 0.00 | flat | exact no-op diagnostic |

All `evals@v3` hard gates for every config and both systems: leaks 0,
expired/future 0, superseded 0, isolation 0, abstention 0, `as_of` 1.000
(32/32), lineage 11/11, context-budget violations 0/20.

Per-config `evals@v3` resource/latency/tokens (all cost US$0; determinism
`repeats=2, identical=true`):

| Config | Report run-id | Runtime (s) | Ingest (items/s) | Peak RSS (MiB) | p50/p95 B (ms) | p50/p95 C (ms) | Tokens C mean/p50/p95 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Default hybrid P1 | `evals@v3-20261228T2343Z-e252276` | 751.09 | 31.71 | 1727.8 | 6.110 / 11.806 | 159.311 / 215.639 | 184.9 / 220 / 326 |
| H1-D | `evals@v3-20261228T2359Z-048c346` | 752.23 | 31.68 | 1733.9 | 6.235 / 11.872 | 160.137 / 208.690 | 185.2 / 220 / 328 |
| H2-K20 | `evals@v3-20261229T0012Z-4dbd9e2` | 759.37 | 31.34 | 1731.8 | 6.048 / 10.358 | 160.561 / 208.826 | 184.6 / 220 / 326 |
| H2-SW2 | `evals@v3-20261229T0024Z-7ee4bb3` | 751.69 | 31.69 | 1734.4 | 6.072 / 10.995 | 159.341 / 210.649 | 185.0 / 221 / 326 |
| H2-LW2 | `evals@v3-20261229T0037Z-a3073ba` | 748.26 | 31.86 | 1727.8 | 5.918 / 10.449 | 160.022 / 206.984 | 184.4 / 219 / 326 |
| H2-T35 | `evals@v3-20261229T0049Z-2d7a0f3` | 820.79 | 29.00 | 1732.7 | 6.046 / 10.493 | 159.541 / 210.500 | 184.9 / 220 / 326 |
| H3-KBCTX | `evals@v3-20261229T0103Z-329f351` | 1663.22 | 13.55 | 2056.3 | 5.733 / 10.694 | 160.739 / 209.500 | 184.7 / 219 / 326 |
| H3-TR256 | `evals@v3-20261229T0131Z-443a5ee` | 758.15 | 31.44 | 1732.2 | 6.763 / 14.382 | 160.381 / 205.525 | 184.9 / 220 / 326 |

H3-KBCTX ran for 1663.22 s (≈27.7 min, 2 repeats) due to embedding the full
parent document per KB chunk; it stayed within the local CPU/US$0 budget and
produced its deterministic report, so no budget-probe stop was needed.

### Anchor LoCoMo v2 — H1 lexical-only and H2-K20 candidate

**H1 lexical-only vs hybrid (item 89 subsumed).** Current engine
`--lexical-only`, 2 repeats identical (`locomo-retrieval-v2-123-h1-lexical-r1/r2`):

| Mode | CE five / short / long (hits; %) | R@1 | R@3 | R@10 | MRR | nDCG@10 | Runtime | Peak RSS | p50 / p95 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Lexical-only (no model) | 598 / 732 / 857 = 39.06 / 47.81 / 55.98% | 0.229159 | 0.369787 | 0.494824 | 0.345782 | 0.367384 | 25.26 / 22.39 s | 33.6 / 33.9 MiB | 5.851 / 8.705 ms (r1) |
| Hybrid default (P1) | 538 / 723 / 907 = 35.14 / 47.22 / 59.24% | 0.185663 | 0.320407 | 0.484039 | 0.300032 | 0.332389 | 1505.61 / 1488.82 s | 1656.0 / 1665.4 MiB | 118.158 / 176.874 ms (r1) |
| Lexical − hybrid | +60 / +9 / −50 hits; +3.92 / +0.59 / −3.27 pp | +4.35 pp | +4.94 pp | +1.08 pp | +4.58 pp | +3.50 pp | — | — | — |

Reading: on the anchor, lexical-only beats hybrid on complete-evidence `five`
(+3.92 pp) and `short` (+0.59 pp) and on all ranking metrics (R@1/R@3 +4–5 pp),
while hybrid beats lexical on complete-evidence `long` (+3.27 pp, 907 vs 857
hits). On `evals@v3` in contrast, hybrid C massively beats lexical B
(R@1 0.820 vs 0.383, MRR 0.842 vs 0.566) and dense-only beats both. Item 89
(LoCoMo lexical-only vs hybrid) is therefore answered by this table on the
current engine/granite fp32; no separate run or article changes were made.

**H2-K20 anchor — 2 repeats identical** (`locomo-retrieval-v2-123-h2-rrf-k20-r1/r2`):

| Metric | Default hybrid (P1) | H2-K20 r1 / r2 | Δ (both repeats) | MDE check |
| --- | --- | --- | --- | --- |
| CE five hits (%) | 538 (35.1404) | 577 / 577 (37.6878) | +39, +2.55 pp | ≥ 2.0 pp improvement on anchor |
| CE short hits (%) | 723 (47.2240) | 753 / 753 (49.1835) | +30, +1.96 pp | below 2.0 pp |
| CE long hits (%) | 907 (59.2423) | 912 / 912 (59.5689) | +5, +0.33 pp | below 2.0 pp |
| R@1 | 0.185663 | 0.186965 | +0.13 pp | positive |
| R@3 | 0.320407 | 0.332581 | +1.22 pp | positive |
| R@10 | 0.484039 | 0.512368 | +2.83 pp | ≥ 2.0 pp improvement on anchor |
| MRR | 0.300032 | 0.310968 | +1.09 pp | positive |
| nDCG@10 | 0.332389 | 0.347161 | +1.48 pp | positive |
| Runtime | 1505.61 / 1488.82 s | 1476.32 / 1488.31 s | −2.0% / −0.03% | — |
| Peak RSS | 1655.98 / 1665.44 MiB | 1684.27 / 1660.73 MiB | +1.7% / −0.3% | — |
| Search p50 / p95 | 118.158 / 176.874 ms | 117.204 / 169.168 ms (r1); 117.103 / 175.189 ms (r2) | p50 −0.8% / −0.1%; p95 −4.4% / +1.5% | — |
| Ingest | 4.55 / 4.59 turns/s | 4.63 / 4.59 turns/s | — | — |

Anchor grouping check for H2-K20: no >= 2.0 pp regression in any complete-evidence
category (`five/short/long` min delta = −0.31 pp, temporal long) or any ranking
category/conversation (min delta = −0.02 pp MRR conv-47); category/set gains
are concentrated in single-hop (five +3.69 pp, short +2.74 pp), temporal (five
+1.88 pp, short +1.56 pp), open-domain short +2.17 pp and ranking R@10
(single-hop category +4.34 pp). H2-K20 improves
CE five +2.55 pp and R@10 +2.83 pp on the anchor and R@10 +2.26 pp on
`evals@v3`, with no >= MDE regression anywhere and flat hard gates.

### P2 adoption verdicts

- **H2-K20 (RRF k=60 -> 20) — PROPOSED FOR ADOPTION.** Meets the pre-registered
  H2/H3 rule: improves ≥ MDE on the anchor (CE five +2.55 pp; R@10 +2.83 pp)
  and on `evals@v3` (R@10 +2.26 pp; evals acceptance rule ΔR@10 overall >= +2 pp),
  no >= MDE regression on either suite/any reported group, all `evals@v3` hard
  gates flat 0/11/11/`as_of` 1.000/ctx 0. Exact patch for a follow-up decision:
  `docs/design/evals/patches/123-h2-rrf-k20.patch` (sha256
  `9b334be390ef9455ad245891f7afba9f24127342abaa305cd8363204712ed06a`),
  changing the RRF rank constant from 60 to 20 in
  `internal/infra/sqlite/memory_service.go` (`Search` fusion) and
  `internal/infra/sqlite/knowledge_sqlite.go` (`fuseKBRanks`). **No engine
  change is committed on the deliverable branch**; adoption requires a
  follow-up engine PR with tests (`memory_reserve_test.go`/hybrid tests
  expectations) and native review/owner decision. Caveat: evals MRR gain is
  only +0.34 pp and anchor CE short/long gains are below MDE; the adoption
  case rests on R@10 (evals and anchor) and anchor CE five.
- **H2-SW2 — not adopted.** Regresses overall R@1 −3.01 pp and multiple
  groups >= MDE despite R@10 +3.01 pp; blocked on `evals@v3`.
- **H2-LW2 — not adopted.** Broad regressions (R@1 −32.33 pp, MRR −18.87 pp,
  nDCG −14.57 pp).
- **H2-T35 — not adopted (exact no-op diagnostic).** All metrics unchanged;
  threshold 0.35 drops no candidate that affects rankings in this dataset.
- **H3-KBCTX — not adopted (diagnostic only).** Overall R@10 +0.75 pp below
  MDE; KB category R@10 +6.67 pp (one case); runtime +121% / RSS +19%.
- **H3-TR256 — not adopted (exact no-op diagnostic).** All passages relevant
  here are already ≤ 256 runes, so embeddings are unchanged.
- **H1-D dense-only — diagnostic only, not adopted.** Strong evals@v3 overall
  gains (+2.26 R@1 / +6.02 R@3 / +3.01 R@10 / +3.76 MRR / +3.67 nDCG pp) with
  flat gates, but category regressions vs default hybrid (procedencia R@1
  −5.41/MRR −2.70 pp; updates-lineage R@1 −3.33 pp), H1 is not an H2/H3
  adoption lever, and anchor dense-only was not run under the bounded budget.
  The finding is diagnostic: a dense-only branch is a strong candidate for a
  future pre-registered experiment, not an adoption under item 123.

## Deliverable files and checks

- **New immutable reports (copied byte-for-byte from runs):**
  - Anchor LoCoMo v2: `internal/bench/locomo/reports/locomo-retrieval-v2-123-p1-r1.{json,md}`,
    `...-r2.{json,md}`, `locomo-retrieval-v2-123-h1-lexical-r1.{json,md}`,
    `...-r2.{json,md}`, `locomo-retrieval-v2-123-h2-rrf-k20-r1.{json,md}`,
    `...-r2.{json,md}` — 12 new files.
  - `evals@v3`: `internal/evals/reports/evals-v3/evals@v3-20261228T2343Z-e252276.{json,md}`,
    `evals@v3-20261228T2359Z-048c346.{json,md}`,
    `evals@v3-20261229T0012Z-4dbd9e2.{json,md}`,
    `evals@v3-20261229T0024Z-7ee4bb3.{json,md}`,
    `evals@v3-20261229T0037Z-a3073ba.{json,md}`,
    `evals@v3-20261229T0049Z-2d7a0f3.{json,md}`,
    `evals@v3-20261229T0103Z-329f351.{json,md}`,
    `evals@v3-20261229T0131Z-443a5ee.{json,md}` — 16 new files; 8 append-only
    rows appended to `internal/evals/reports/evals-v3/HISTORY.md`.
- **Patches (new):** `docs/design/evals/patches/123-h1-dense-only.patch`
  (`e04fa352…`), `123-h2-rrf-k20.patch` (`9b334be3…`),
  `123-h2-sem-weight2.patch` (`b0cfcd03…`),
  `123-h2-lex-weight2.patch` (`0c89d365…`),
  `123-h2-sem-threshold035.patch` (`a62928fa…`),
  `123-h3-kb-context.patch` (`6b740623…`),
  `123-h3-embed-truncate256.patch` (`330d315b…`); all `git apply --check`
  clean against `e252276`.
- **Document:** `docs/design/evals/experiments-123.md` (this file).
- **Not modified:** existing reports/HISTORY rows, `contract.md`,
  `canonical-table.md`, existing patches/auditions, product engine code.
- **Checks:** `PATH=$HOME/.local/go/bin:$PATH CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build ./... && go vet ./... && go test -count=1 ./...` — **PASS** (all packages ok; `internal/infra/sqlite` 4.737 s, `internal/evals` 1.226 s, `internal/bench/longmemeval` 1.457 s). Diff vs `origin/main` contains only allowed surfaces: new report files under `internal/bench/locomo/reports/` and `internal/evals/reports/evals-v3/`, the append-only 8-row `HISTORY.md` addition, new `docs/design/evals/experiments-123.md`, and new `docs/design/evals/patches/123-*.patch`; no product engine changes, no prior report/HISTORY/contract/canonical-table/canonical-audition edits. Worktree clean after commit except untracked `.atl/`.

## Caveats

- **P1 evals@v3 RSS breach is measurement-side vs identical engine code:**
  `e252276` has no product-engine Go code diff vs the `457bf87` baseline commit
  (the only Go diff in that range is the unrelated new `internal/bench/locomoconv`
  benchmark harness from PR #12); this run's
  1727.8 MiB is consistent with earlier item 122 runs on the same host
  (1718.1–1719.3 MiB on `058300f`/`fc25b2d`, 1212.6–1251.5 MiB on
  `83a186f`/`8ca99d4`) and above the `457bf87` baseline 1165.5 MiB. Under D7
  this measured run is FAIL and blocks rollover pending investigation; no code
  change was made to hide it.
- **P2 bounded scope:** H2/H3 anchor runs were limited by pre-registration to
  evals@v3 adoption candidates plus H1 lexical-only; dense-only anchor was not
  run. H3-KBCTX's 1663 s runtime reflects embedding the parent document for
  every KB chunk; no time cap was exceeded (US$0, cached CPU).
- **Determinism / MDE:** quality and gate metrics were identical across the 2
  repeats of every report (noise floor 0; MDE = 2.0 pp), while runtime, RSS
  and latency vary with host load and Go runtime GC timing.
- **Item 89:** subsumed by P2 H1; no separate run or article changes were made.
- **Raw data/models:** raw datasets, model artifacts and scratch dirs remain
  outside the deliverable branch; cost US$0 throughout.
