# Item 130 follow-up — paired P1 D7 RSS re-measure

Status: pre-registered before run (protocol text below is verbatim and unchanged; results appended in the dedicated results section after the run). Rules: `docs/design/evals/contract.md` and owner item 130 decision. This document does not modify the contract, canonical table, prior reports or existing HISTORY rows.

---

## Item 130 follow-up — paired P1 D7 RSS re-measure: baseline `457bf87` vs current main `3b3ec2e` (pre-registered before run)

**Context and owner decision.** The item 130 one-shot re-measure (fresh main `1a8b595`, pinned env, idle host) again measured `evals@v3` peak RSS 1720.69 MiB vs the historical registered baseline value 1165.54 MiB = +47.63% > +15% (`docs/design/evals/experiments-130.md`), while quality/gates and all other D7 checks passed; the historical baseline value is far below every same-host run of the current engine (1212.6–1727.8 MiB across items 122/123/130). Owner decision (item 130): re-measure **paired** — baseline `457bf87` and current main `3b3ec2e` (which includes the owner-approved H2-K20 RRF k=20 adoption, PR #21) in the same session on the same host — and apply the D7 tolerances to the paired comparison, before any rollover decision. **Thresholds (D7 +10%/+15%, MDE 2.0 pp) and the registered quality baselines are unchanged; only the resource baseline becomes the fresh paired baseline run (owner item 130 decision), not the historical 1165.54 MiB value.**

**Arms and provenance.**
- **A = baseline:** fresh clean checkout/worktree at exact `457bf87`; build `openlore`, `openlore-evals`, `openlore-bench` fresh from it.
- **B = candidate:** fresh clean checkout/worktree at exact `origin/main` = `3b3ec2e` (verify at pre-registration; if main moved before the run, stop and re-pre-register); build the same three binaries fresh from it.
- Same Go toolchain for both arms (record `go version`; Go 1.27.5 if available), same build env (`CGO_ENABLED=0 GOMAXPROCS=2 GOGC=100 GODEBUG=gctrace=0 GOPROXY=off`), record binary sha256 for all three binaries per arm and compare `457bf87` `openlore` sha with the historical anchor binary `c85f134b…` as information only (a toolchain difference does not invalidate the fresh paired build). Product-engine diff between the arms is exactly the owner-approved H2-K20 change (`internal/infra/sqlite/memory_service.go`, `knowledge_sqlite.go`, k=60→20; plus tests). Datasets/model/tokenizer identical to item 123/130 and hash-verified: granite fp32 `onnx/model.onnx` sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`; `locomo10.json` sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`; `evals@v3` dataset sha256 `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211`, manifest `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`; tokenizer Qwen3-0.6B sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`. Each arm's reports must show its own clean commit (`457bf87` / `3b3ec2e`), dirty false; run `openlore-evals` with cwd in the matching clean arm worktree, and `openlore-bench locomo-v2` with that arm's `openlore` binary.

**Session, order and environment.** Single fresh worker, single continuous session, same host, back-to-back, no other heavy jobs. Run order per suite is **ABBA** (A1, B1, B2, A2): 4 independent executions per suite = 2 per arm. Anchor LoCoMo v2: raw-question hybrid granite fp32, 2 runs per arm (4 reports). `evals@v3`: `-systems B,C -repeat 2`, 2 independent executions per arm (4 reports; 2 internal repeats each); total expected wall time ~2.5–3 h, US$0. Env identical to item 130 and recorded: `CGO_ENABLED=0 GOMAXPROCS=2 GOGC=100 GODEBUG=gctrace=0 GOPROXY=off`, `GOMEMLIMIT` unset, `OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models`, `TMPDIR=/tmp/opencode`, `XDG_CACHE_HOME=/tmp/opencode`; effective env recorded. Host-idle evidence: record loadavg and an ambient CPU sample during the run; the benchmark itself at `GOMAXPROCS=2` is expected to be the top CPU process (~160–200% CPU); ambient unrelated CPU must stay low (no other Orca worker/build/benchmark; a brief ambient spike ≤ ~15% CPU is tolerated). Measurement unchanged: `evals@v3` peak RSS = runner-process VmHWM (`/proc/self/status`); anchor peak RSS = max VmHWM across `openlore` MCP server processes; no `/usr/bin/time -v` and no harness change. A run is invalid only on documented external interference (crash/OOM/process kill, or another worker/build/benchmark active); one invalidated attempt may be repeated once under the same protocol and both recorded. No retry after a valid FAIL.

**Pre-registered decision rule (one-shot paired D7 P1 decision run).** PASS iff ALL hold:
1. **Quality (vs registered baselines, unchanged):** candidate arm has no quality metric regression >= MDE (MDE = max(0.02, noise floor) = 2.0 pp) vs the registered baselines — anchor `locomo-retrieval-v2-embedding-granite-97m-r2-fp32` (CE five/short/long + ranking R@1/R@3/R@10/MRR/nDCG@10) and `evals@v3-20261228T1431Z-457bf87` (B/C R@1/R@3/R@10/MRR/nDCG@10 overall and group breakdowns: sets, categories, languages, cross-lingual); all `evals@v3` hard gates flat (leaks 0, expired/future 0, superseded 0, isolation 0, abstention 0, `as_of` 1.000 32/32, lineage 11/11, context budget 0/20); 2 internal repeats identical (`determinism.identical=true`). Expected improvements from H2-K20 are allowed and recorded as the new candidate values. Sanity check: the baseline arm reproduces the registered baseline quality/gates exactly (0.00 pp); if not, the session is invalid and investigated, not a verdict.
2. **Resources (D7 tolerances applied to the paired session):** for each suite, let `A_rss` = mean of the two baseline-arm peak RSS values and `A_rt`/`A_p50` = mean of the two baseline-arm runtime / search p50 values. PASS requires, for EACH of the two candidate-arm runs: peak RSS <= 1.15 × `A_rss`; runtime <= 1.10 × `A_rt`; search p50 <= 1.10 × `A_p50` (evals@v3: both system B and C p50; anchor: overall p50). Report both arms' individual values and all ratios.
3. **Disposition:** PASS -> the +47% is confirmed as a measurement/host-regime artifact; issue #19 is closed with the paired evidence and the canonical-row rollover is unblocked (separate docs PR with owner OK updating the `evals@v3` canonical row to the candidate report `evals@v3-<ts>-3b3ec2e`, whose new H2-K20 metrics are the row values and must show no regression vs `457bf87`; the `457bf87` baseline report/rows stay immutable as history; the fixed anchor LoCoMo row is unchanged). FAIL -> #19 stays open, the canonical row stays at `457bf87`, rollover remains blocked, and the engine-memory RSS regression is investigated; any further re-measure needs a new pre-registration and owner decision.

**Deliverables:** new immutable reports for both arms — anchor `internal/bench/locomo/reports/locomo-retrieval-v2-130b-{a1,a2,b1,b2}.{json,md}` and `evals@v3` reports `evals@v3-<ts>-457bf87` (×2) + `evals@v3-<ts>-3b3ec2e` (×2) with 4 append-only HISTORY rows — plus `docs/design/evals/experiments-130-paired.md` (pre-registration committed before the runs in a separate commit, results appended after; host/env/binary shas, both arms' values, ratios vs caps, verdict) and the outcome posted on issue #19. No edits to prior reports, contract, canonical table (rollover is the separate PR) or engine code.

---

## Results — paired P1 D7 RSS re-measure (appended after run)

### Host, provenance and environment

- **Host:** `erickdevup-IdeaPad-3-14ITL05`, Linux
  `7.0.0-43-generic #43~24.04.1-Ubuntu SMP PREEMPT_DYNAMIC Sat Oct 31 06:52:47 UTC 2 x86_64`,
  4 logical CPUs (`11th Gen Intel(R) Core(TM) i3-1115G4 @ 3.00GHz`).
- **Pre-registration:** committed before the run as `41dea21`
  (`docs(evals): pre-register paired item 130 RSS re-measure`), protocol text
  above unchanged; pre-run copy `/tmp/opencode/item130b/pre-registration.md`
  sha256 `b6b45329fcfb0533188ef6f69843e319bde76c3c67f8b0f00f768c746df0a452`
  identical to the pre-registration bytes at `41dea21`.
- **Arm checkouts (clean):** arm A `/tmp/opencode/item130b/armA` detached at
  `457bf87e8dc64d37cda0e3ca620b21326006c600`; arm B
  `/tmp/opencode/item130b/armB` detached at
  `3b3ec2eab361cfcf8887c5b302a6de1b944d6d1d`; `git status --porcelain` empty
  for both. Fresh binaries built from those checkouts with pinned build env
  (`CGO_ENABLED=0 GOMAXPROCS=2 GOGC=100 GODEBUG=gctrace=0 GOPROXY=off`,
  `go1.27.5 linux/amd64`); `go version -m` on all six binaries reports
  `CGO_ENABLED=0`, `GOOS=linux`, `GOARCH=amd64`, `vcs=git`, matching
  `vcs.revision` and `vcs.modified=false`.
- **Toolchain:** `go version go1.27.5 linux/amd64`.
- **Binary sha256:**
  - Arm A (`457bf87`): `openlore` `84e500702a49cb4de45ca0ff5b2e270f638ba3cb936739fc7e4bc8b322aa8c06`;
    `openlore-evals` `c5b8e6aa610da7c497f1ae1e18399ec32d57c88b52b6a5d6883dd664b75403f2`;
    `openlore-bench` `8b82838b2e90df9355ba9169387c56293611f603729d2f0bad3abc6a67d4d214`.
  - Arm B (`3b3ec2e`): `openlore` `489f1ea980d011633bdb64d37df7f765bf0bb41099d5a57998a122805dd7cb90`;
    `openlore-evals` `cd66dd1519992a3897c586ad52bdf08d3cf39348185b9cf5dc292725e5864e50`;
    `openlore-bench` `29e08a1a31be256d9db2e0890ceae6960bbfa3aab0c614ac5835433ddbf73c0b`.
  - **Info only:** arm A `openlore` sha `84e50070…` differs from the historical
    anchor binary `c85f134bb9b138d053a0746a4bea6ddb22923110994c37e4d7354f537bc7e1ff`
    (fresh paired build; a toolchain/build difference does not invalidate the
    fresh paired build per pre-registration).
- **Effective run env:** `CGO_ENABLED=0 GOMAXPROCS=2 GOGC=100 GODEBUG=gctrace=0
  GOPROXY=off`, `GOMEMLIMIT` unset, `OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models`,
  `TMPDIR=/tmp/opencode`, `XDG_CACHE_HOME=/tmp/opencode`, `HOME=/home/erickdevup`,
  `SHELL=/bin/bash`, `LANG=es_CU`. Full sorted effective env recorded at
  `/tmp/opencode/item130b/logs/effective-env.txt` (scratch, not committed
  because the ambient desktop env contains credentials).
- **Verified artifacts:** all four anchor reports record dataset
  `locomo10.json` sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`,
  model granite fp32 `onnx/model.onnx` sha256
  `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`, tokenizer
  Qwen3-0.6B sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`,
  retrieval hybrid raw-question, US$0. All four `evals@v3` reports record
  dataset sha256 `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211`,
  manifest sha256 `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`,
  180 cases (133 ranking), systems B,C, 2 internal repeats, US$0.
- **Per-report commit binding:** anchor reports carry
  `openlore_binary_sha256` = arm A `84e50070…` (a1,a2) / arm B `489f1ea9…`
  (b1,b2), each bound to its clean `vcs.revision` above; `evals@v3` reports
  carry `openlore_commit` `457bf87e8dc64d37cda0e3ca620b21326006c600` (a1,a2) /
  `3b3ec2eab361cfcf8887c5b302a6de1b944d6d1d` (b1,b2) and `openlore_dirty=false`.
- **Run sequence (single sequential session, ABBA per suite, all exit 0,
  2026-12-29T16:44:06Z–19:14:33Z):**
  - anchor (v2): a1 16:44:06–17:09:03Z, b1 17:09:03–17:33:52Z,
    b2 17:33:52–17:58:39Z, a2 17:58:39–18:23:30Z;
  - `evals@v3`: a1 18:23:30–18:36:24Z, b1 18:36:24–18:49:09Z,
    b2 18:49:09–19:01:52Z, a2 19:01:52–19:14:33Z.
- **Measurement method:** unchanged (`evals@v3` runner-process VmHWM from
  `/proc/self/status`; anchor max VmHWM across `openlore` MCP server processes);
  no `/usr/bin/time -v` wrapper and no harness change.
- **Host load and ambient CPU (disclosed):** before start loadavg
  `1.25 1.23 0.93`; after finish `2.20 2.26 2.30`; `uptime` before
  `up 2 days, 1:07, load average: 1,25, 1,23, 0,93`, after
  `up 2 days, 3:37, load average: 2,20, 2,26, 2,30`. A 30 s sampler took 301
  samples (16:44:06–19:14:13Z): 1-min loadavg `1.25–3.35`, mean `2.37`. In
  299/301 samples the top CPU process was the benchmark itself (`openlore`
  117–194% or `openlore-evals` 173–183%, with `openlore-bench` parent ≤42.2%
  CPU = the pinned `GOMAXPROCS=2` threads plus driver). The two exceptions were
  the first sample before ramp-up (16:44:06Z, top `opencode` 7.2%) and one
  sample at 18:49:12Z where `ps` itself (the sampler, lifetime-% artifact) led
  at 100% over `openlore-evals` 65.1%. Ambient `opencode` was normally
  ≤7.2%; documented brief bursts during `evals@v3` a1 only: 18:25:11–18:27:11Z
  two `opencode` processes at 48.9%/19.2% decaying to 6.0/2.2% (and
  `codebase-memory` ≤9.8%), plus one sample at 18:32:11Z with `opencode` 100%
  and `bash` 25% (adjacent samples ≤2.2% `opencode`); other ambient processes
  were `cinnamon` 2.3%, `orca-ide` 1.5%, `flatpak-system-` 2.3%,
  `npm exec @playwright` 2.9%, `orca-runtime` 3.0%. No other Orca
  worker, build or benchmark process was observed and no crash/OOM/process
  kill occurred (all 8 exits 0). Per the pre-registered invalidation clause
  (invalid only on crash/OOM/process kill or another worker/build/benchmark
  active), the session is valid and was not repeated; a1 `evals@v3` quality/
  gates are exact baseline and its runtime is within +1.8% of a2.

### Artifact verification and render consistency

- All 8 reports exist and are byte-for-byte copies of the completed run
  outputs (`cp`, `cmp` clean).
- Render consistency (existing package renderers): each report JSON parses
  into the report type and re-serializes byte-identically, and its `.md`
  matches `RenderMarkdown` / `RenderMarkdownV2` output byte-for-byte (4 anchor
  and 4 `evals@v3` reports).
- Baseline arm A reproduces both registered baselines exactly: anchor a1/a2
  `complete_evidence` and `ranking` blocks equal the registered
  `locomo-retrieval-v2-embedding-granite-97m-r2-fp32` report (0.00 pp all
  metrics); `evals@v3` a1/a2 B/C metrics, gates and all group breakdowns
  equal the registered `evals@v3-20261228T1431Z-457bf87` report (0 diffs).
- Determinism: anchor a1=a2 and b1=b2 metric blocks identical after parsing;
  `evals@v3` all four reports `determinism.repeats=2`,
  `determinism.identical=true` (a1/a2 metrics sha256
  `38600682eefb9e714d6938c9db6c51fc2ca0b67912f65bde212178c0db30842c` ×2,
  b1/b2 `1275cfdebaa33a25cd0282260e3dc87ff6850b40fe90e42f65191a35e6ca6cdf`
  ×2), and b1/b2 system blocks identical excluding latency.

### Anchor LoCoMo v2 — quality, gates and resources

| Metric | Registered baseline | A1 (`457bf87`) | A2 (`457bf87`) | B1 (`3b3ec2e`) | B2 (`3b3ec2e`) | B delta vs baseline |
| --- | --- | --- | --- | --- | --- | --- |
| CE five hits (%) | 538 (35.1404) | 538 (35.1404) | 538 (35.1404) | 577 (37.6878) | 577 (37.6878) | +2.55 pp |
| CE short hits (%) | 723 (47.2240) | 723 (47.2240) | 723 (47.2240) | 753 (49.1835) | 753 (49.1835) | +1.96 pp |
| CE long hits (%) | 907 (59.2423) | 907 (59.2423) | 907 (59.2423) | 912 (59.5689) | 912 (59.5689) | +0.33 pp |
| R@1 | 0.185663 | 0.185663 | 0.185663 | 0.186965 | 0.186965 | +0.13 pp |
| R@3 | 0.320407 | 0.320407 | 0.320407 | 0.332581 | 0.332581 | +1.22 pp |
| R@10 | 0.484039 | 0.484039 | 0.484039 | 0.512368 | 0.512368 | +2.83 pp |
| MRR | 0.300032 | 0.300032 | 0.300032 | 0.310968 | 0.310968 | +1.09 pp |
| nDCG@10 | 0.332389 | 0.332389 | 0.332389 | 0.347161 | 0.347161 | +1.48 pp |

Quality: baseline arm A reproduces the registered baseline exactly (0.00 pp);
candidate arm B has no metric regression >= MDE (2.0 pp) — all deltas are
non-negative improvements (worst anchor category delta −0.31 pp = 1 hit,
`temporal` long 70.625→70.3125, below MDE). PASS.

| Anchor resource | A1 | A2 | A mean | 1.15×/1.10× cap | B1 | B2 | B mean | B1 / B2 ratio vs cap |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Peak RSS (MiB) | 1680.16 | 1651.05 | 1665.60 | ≤ 1915.44 | 1658.85 | 1661.18 | 1660.02 | 0.9960 / 0.9973 (−0.41% / −0.27%) PASS |
| Runtime (s) | 1496.78 | 1490.70 | 1493.74 | ≤ 1643.11 | 1489.08 | 1487.01 | 1488.04 | 0.9969 / 0.9955 (−0.31% / −0.45%) PASS |
| Search p50 (ms) | 118.227 | 117.714 | 117.971 | ≤ 129.768 | 117.738 | 117.602 | 117.670 | 0.9980 / 0.9969 (−0.20% / −0.31%) PASS |
| Search p95 (ms) | 171.050 | 169.255 | 170.153 | — | 170.956 | 170.445 | 170.701 | supporting |
| Ingest (turns/s) | 4.59 | 4.58 | 4.58 | — | 4.59 | 4.60 | 4.59 | supporting |

### `evals@v3` — quality, gates and resources

| Metric | Registered baseline (`457bf87`) | A1 / A2 (`457bf87`) | B1 / B2 (`3b3ec2e`) | B vs baseline |
| --- | --- | --- | --- | --- |
| B R@1 / R@3 / R@10 | 0.383459 / 0.781955 / 0.864662 | identical | identical | 0.00 pp |
| B MRR / nDCG@10 | 0.565924 / 0.640779 | identical | identical | 0.00 pp |
| C R@1 / R@3 / R@10 | 0.819549 / 0.857143 / 0.887218 | identical | 0.819549 / 0.857143 / 0.909774 | 0.00 / 0.00 / +2.26 pp |
| C MRR / nDCG@10 | 0.842052 / 0.852880 | identical | 0.845477 / 0.860546 | +0.34 / +0.77 pp |
| Group breakdowns (sets, categories, languages, cross-lingual) | — | identical (0.00 pp) | B identical; C non-negative changes only (e.g. `detalles_exactos` R@10 +20.00 pp = 1 case, `kb` R@10 +13.33 pp, `retrieval-core` R@10 +8.11 pp) | no metric regressed (min delta 0.00 pp) |
| Hard gates B / C | leaks 0, expired/future 0, superseded 0, isolation 0, abstention 0, `as_of` 1.000 (32/32), lineage 11/11, context budget 0/20 | identical | identical | flat |
| Determinism | 2 repeats identical (`38600682…`) | repeats=2 identical | repeats=2 identical (`1275cfde…`) | true |

Quality: baseline arm A reproduces registered baseline metrics/gates/groups
exactly (0.00 pp); candidate arm B has no quality metric regression >= MDE
(2.0 pp) in overall or any group breakdown (B unchanged; C R@10 +2.26 pp,
MRR +0.34 pp, nDCG@10 +0.77 pp, other C metrics unchanged); all hard gates
flat; 2 internal repeats identical in all four reports. PASS.

| `evals@v3` resource | A1 | A2 | A mean | cap | B1 | B2 | B mean | B1 / B2 ratio vs cap |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Peak RSS (MiB) | 1341.85 | 1731.52 | 1536.69 | ≤ 1767.19 | 1731.39 | 1732.26 | 1731.83 | 1.1267 / 1.1273 (+12.67% / +12.73%) PASS |
| Runtime (s) | 774.63 | 760.61 | 767.62 | ≤ 844.38 | 764.78 | 762.29 | 763.53 | 0.9963 / 0.9931 (−0.37% / −0.69%) PASS |
| Search p50 B (ms) | 5.849 | 5.879 | 5.864 | ≤ 6.450 | 6.158 | 6.300 | 6.229 | 1.0502 / 1.0743 (+5.02% / +7.43%) PASS |
| Search p50 C (ms) | 161.004 | 162.691 | 161.848 | ≤ 178.032 | 160.870 | 161.692 | 161.281 | 0.9940 / 0.9990 (−0.60% / −0.10%) PASS |
| Search p95 B / C (ms) | 9.023 / 212.103 | 9.696 / 209.284 | — | — | 9.479 / 215.243 | 11.161 / 214.883 | — | supporting |
| Ingest (items/s) | 30.67 (21564 / 703.07 s) | 31.33 (688.33 s) | 31.00 | — | 31.14 (692.52 s) | 31.25 (689.97 s) | 31.20 | supporting |
| Tokens/query B mean/p50/p95 | 172.2 / 215 / 329 | 172.2 / 215 / 329 | — | — | 172.2 / 215 / 329 | 172.2 / 215 / 329 | — | identical |
| Tokens/query C mean/p50/p95 | 184.9 / 220 / 326 | 184.9 / 220 / 326 | — | — | 184.6 / 220 / 326 | 184.6 / 220 / 326 | — | slightly lower |
| Cost | US$0.00 | US$0.00 | — | — | US$0.00 | US$0.00 | — | — |

Note: baseline arm peak RSS was bimodal across the two valid runs (A1
1341.85 MiB vs A2 1731.52 MiB, spread 389.67 MiB). The pre-registered rule
uses the mean of the two baseline-arm values (A_rss = 1536.69 MiB); both
candidate runs (1731.39/1732.26 MiB) are +12.7% over that mean, within the
+15% cap. The historical registered value (1165.54 MiB) is below both paired
baseline-arm runs, consistent with a host-regime/measurement artifact.

### Verdict (pre-registered decision rule)

- **1. Quality: PASS.** Baseline arm reproduces both registered baselines
  exactly (0.00 pp quality/gates); candidate arm has no quality metric
  regression >= MDE (2.0 pp) on either suite overall or in any group
  breakdown (H2-K20 improvements recorded as new candidate values: anchor CE
  five +2.55 pp / R@10 +2.83 pp; `evals@v3` C R@10 +2.26 pp / MRR +0.34 pp /
  nDCG@10 +0.77 pp; B unchanged); all `evals@v3` hard gates flat; determinism
  `identical=true` in all four `evals@v3` reports and anchor repeats identical.
- **2. Resources (D7 tolerances on the paired session): PASS.** Anchor: B1/B2
  peak RSS 1658.85/1661.18 MiB ≤ 1915.44 MiB (cap 1.15×A_rss 1665.60), runtime
  1489.08/1487.01 s ≤ 1643.11 s (cap 1.10×A_rt 1493.74), search p50
  117.738/117.602 ms ≤ 129.768 ms (cap 1.10×A_p50 117.971) — all PASS.
  `evals@v3`: B1/B2 peak RSS 1731.39/1732.26 MiB ≤ 1767.19 MiB (cap 1.15×A_rss
  1536.69) — +12.67%/+12.73%, PASS; runtime 764.78/762.29 s ≤ 844.38 s (cap
  1.10×A_rt 767.62), PASS; search p50 B 6.158/6.300 ms ≤ 6.450 ms (cap
  1.10×A_p50 5.864) — +5.02%/+7.43%, PASS; search p50 C
  160.870/161.692 ms ≤ 178.032 ms (cap 1.10×161.848), PASS.
- **3. Disposition: PASS.** All pre-registered conditions hold on a valid
  session (8/8 runs exit 0; no invalidating interference). Per the
  pre-registered disposition: the +47.63% one-shot RSS gap is confirmed as a
  measurement/host-regime artifact (paired baseline mean 1536.69 MiB vs
  historical 1165.54 MiB; candidate +12.7% over paired baseline mean, within
  +15%); issue #19 is closed with this paired evidence and the canonical-row
  rollover is unblocked as a separate docs PR with owner OK updating the
  `evals@v3` canonical row to candidate report
  `evals@v3-20261229T1849Z-3b3ec2e` (b2; b1 `evals@v3-20261229T1836Z-3b3ec2e`
  has identical metrics), with `457bf87` baseline report/rows left immutable
  as history and the fixed anchor LoCoMo row unchanged. This worker takes no
  rollover/issue action; Gaspy/Arqui handles #19 and rollover.

### Deliverable reports

- `internal/bench/locomo/reports/locomo-retrieval-v2-130b-{a1,a2,b1,b2}.{json,md}`
- `internal/evals/reports/evals-v3/evals@v3-20261229T1823Z-457bf87.{json,md}`
- `internal/evals/reports/evals-v3/evals@v3-20261229T1901Z-457bf87.{json,md}`
- `internal/evals/reports/evals-v3/evals@v3-20261229T1836Z-3b3ec2e.{json,md}`
- `internal/evals/reports/evals-v3/evals@v3-20261229T1849Z-3b3ec2e.{json,md}`
- 4 append-only rows added to `internal/evals/reports/evals-v3/HISTORY.md`.

No edits to prior reports/HISTORY rows, contract, canonical table, engine code
or the pre-registered text above.
