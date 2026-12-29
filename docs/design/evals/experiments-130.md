# Item 130 — item 123 P1 D7 peak-RSS re-measure

Status: pre-registered before run (protocol text below is verbatim and unchanged; results appended in the dedicated results section after the run). Rules: `docs/design/evals/contract.md` and owner item 130 decision. This document does not modify the contract, canonical table, prior reports or existing HISTORY rows.

## Item 130 — item 123 P1 D7 peak-RSS re-measure (pre-registered before run)

**Context.** Item 123 P1 (`docs/design/evals/experiments-123.md`) passed quality parity and all D7 resource checks except `evals@v3` peak RSS: 1727.84 MiB vs registered baseline 1165.54 MiB (`evals@v3-20261228T1431Z-457bf87`) = +48.24% > +15%, so P1 = FAIL, issue #19 is open, and the canonical-row rollover is blocked. Owner decision (item 130): re-measure P1 RSS once with a fresh worker and fixed environment/host before any rollover decision. **Thresholds, D7 tolerances and baseline reports are unchanged.**

**Candidate and provenance.** Clean worktree at `origin/main` = `1a8b595` (includes item 123 PR #20), fresh build (`CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off`); record `go version`, binary sha256 and build commands. Product-engine Go has no diff vs the `457bf87` baseline / `e252276` P1 commits (the only Go diff in that range is the unrelated `internal/bench/locomoconv` harness from PR #12); `internal/evals` and `cmd/openlore-evals` are unchanged since `457bf87`. Datasets/config identical to item 123 P1: granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2` (`onnx/model.onnx`, sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`); `locomo10.json` sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`; `evals@v3` dataset sha256 `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211`, manifest `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`; tokenizer Qwen3-0.6B sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`; anchor LoCoMo v2 hybrid raw-question 2 repeats; `evals@v3 -systems B,C -repeat 2`; US$0; isolated CPU; expected wall time ~1 h.

**Environment (pinned and recorded).** Fresh worker on an idle host (no other Orca workers/builds/benchmarks running during the run; record `uptime`/loadavg before start and after finish and disclose any interference). Explicit env: `CGO_ENABLED=0 GOMAXPROCS=2 GOGC=100 GODEBUG=gctrace=0 GOPROXY=off`, `GOMEMLIMIT` unset, `OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models`, `TMPDIR=/tmp/opencode`, `XDG_CACHE_HOME=/tmp/opencode`; record the full effective env and `go version`. Measurement method unchanged: `evals@v3` peak RSS = runner-process VmHWM (`/proc/self/status`); anchor peak RSS = max VmHWM across `openlore` MCP server processes. No `/usr/bin/time -v` wrapper and no harness change.

**Pre-registered decision rule (one-shot D7 P1 decision run).** Verdict is PASS iff ALL of the following hold on this single run, vs the registered baselines (anchor `locomo-retrieval-v2-embedding-granite-97m-r2-fp32` and `evals@v3-20261228T1431Z-457bf87`), with MDE = max(0.02, measured noise floor) = 2.0 pp and 2 repeats with identical quality/gates:
1. **Quality:** no reported quality metric regresses >= MDE on either suite: `evals@v3` B/C R@1/R@3/R@10/MRR/nDCG@10 (overall and group breakdowns) and anchor CE five/short/long + ranking R@1/R@3/R@10/MRR/nDCG@10; all `evals@v3` hard gates flat (leaks 0, expired/future 0, superseded 0, isolation 0, abstention 0, `as_of` 1.000 32/32, lineage 11/11, context budget 0/20).
2. **Resources (D7):**
   - anchor: runtime <= 2087.95 s (baseline 1898.14 s, +10%); search p50 <= 145.564 ms (132.331 ms, +10%); peak RSS <= 1911.31 MiB (1662.01 MiB, +15%).
   - `evals@v3`: runtime <= 2242.54 s (2038.67 s, +10%); search p50 B <= 14.364 ms (13.0585 ms) and C <= 406.090 ms (369.173 ms), +10%; peak RSS <= 1340.37 MiB (1165.54 MiB, +15%).
3. **Disposition:** PASS -> issue #19 closed with evidence and the canonical-row rollover is unblocked (rollover is a separate documentation PR updating `canonical-table.md`/`HISTORY.md` to the new report, with owner approval). FAIL -> #19 stays open, canonical table stays at the `457bf87` baseline, rollover remains blocked, and the FAIL stands. No automatic second run or retry-after-pass/fail under this pre-registration; a run invalidated by documented external interference (crash/OOM/process kill, or sustained loadavg > 1 during the run) may be repeated once under this same protocol and both attempts recorded. Any fix or further re-measure after a valid FAIL requires a new pre-registration and owner decision.

**Deliverables:** new immutable reports with new run-ids (e.g. `evals@v3-<ts>-1a8b595.{json,md}` + append-only HISTORY row; anchor `locomo-retrieval-v2-130-p1-r1/r2.{json,md}`), `docs/design/evals/experiments-130.md` with host/env/binary sha, table of values vs caps and verdict, and the outcome posted on issue #19. No edits to prior reports, contract, canonical table or engine code.

---

## Results — one-shot D7 P1 re-measure (appended after run)

### Host, provenance and environment

- **Host:** `erickdevup-IdeaPad-3-14ITL05`, Linux
  `7.0.0-43-generic #43~24.04.1-Ubuntu SMP PREEMPT_DYNAMIC x86_64`, 4 logical
  CPUs (`11th Gen Intel(R) Core(TM) i3-1115G4 @ 3.00GHz`), 7.6 GiB RAM.
- **Pre-registration:** committed before the run as `1206673`
  (`docs(evals): pre-register item 130 RSS re-measure`), protocol text above
  unchanged; pre-run copy sha256
  `fa21bbb8648a910bbe60a040d98425ef9ae2fefb924dcf4666ba9d79b163bc4b`.
- **Candidate checkout:** clean detached worktree at
  `1a8b5950ae1837b216e6c47ecd6df2de83ce08a1` (`/tmp/opencode/item130/tree`,
  `git status --porcelain` empty); scratch under `/tmp/opencode/item130`.
- **Toolchain:** `go version go1.27.5 linux/amd64`.
- **Build commands (pinned env):**
  - `PATH=$HOME/.local/go/bin:$PATH CGO_ENABLED=0 GOMAXPROCS=2 GOGC=100 GODEBUG=gctrace=0 GOPROXY=off go build -o /tmp/opencode/item130/bin/openlore ./cmd/openlore`
  - `... go build -o /tmp/opencode/item130/bin/openlore-evals ./cmd/openlore-evals`
  - `... go build -o /tmp/opencode/item130/bin/openlore-bench ./cmd/openlore-bench`
- **Binary sha256 (built fresh from `1a8b595`):**
  - `openlore`: `dd14dafea6cff313bb6e4830823a515ceeb75c920a54de6c1c3fbb39c47965f1`
  - `openlore-evals`: `ae39dcdc9bce6637a48d839ea2b8ff82e7a3c2bfa4ba5b0c1bd6d5a7d9a224a4`
  - `openlore-bench`: `e42b185025a85427d4039d95588f108c94282fdb9f442639eae08c6f8c196207`
- **Effective run env:** `CGO_ENABLED=0 GOMAXPROCS=2 GOGC=100 GODEBUG=gctrace=0
  GOPROXY=off`, `GOMEMLIMIT` unset, `OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models`,
  `TMPDIR=/tmp/opencode`, `XDG_CACHE_HOME=/tmp/opencode`, `HOME=/home/erickdevup`,
  `SHELL=/bin/bash`, `LANG=es_CU`, `PATH` as recorded. Full sorted effective env
  recorded at `/tmp/opencode/item130/logs/effective-env.txt` (scratch, not
  committed because the ambient desktop env contains credentials).
- **Verified artifacts:** granite fp32 `onnx/model.onnx` sha256
  `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`;
  `locomo10.json` sha256
  `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`;
  tokenizer sha256
  `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`;
  `evals@v3` dataset sha256
  `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211`,
  manifest sha256 `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`.
- **Commands (single sequential run, 2026-12-29T03:56:04Z to 04:56:22Z):**
  - anchor r1/r2:
    `/tmp/opencode/item130/bin/openlore-bench locomo-v2 --openlore /tmp/opencode/item130/bin/openlore --dataset /tmp/opencode/item130/datasets/locomo10.json --tokenizer /tmp/opencode/item130/datasets/tokenizer.json --model ibm-granite/granite-embedding-97m-multilingual-r2 --model-file onnx/model.onnx --out-json /tmp/opencode/item130/out/locomo-retrieval-v2-130-p1-r1.json --out-md /tmp/opencode/item130/out/locomo-retrieval-v2-130-p1-r1.md --work-dir /tmp/opencode/item130/work/locomo-130-p1-r1`
    (and `-r2` with matching paths; all exit 0).
  - `evals@v3` (cwd `/tmp/opencode/item130/tree`):
    `/tmp/opencode/item130/bin/openlore-evals -cases internal/evals/datasets/v3 -out /tmp/opencode/item130/out/evals -run-id -repeat 2 -systems B,C -format json,md`
    (exit 0; run-id derived from clean HEAD `1a8b595`).
- **Measurement method:** unchanged (`evals@v3` runner-process VmHWM from
  `/proc/self/status`; anchor max VmHWM across `openlore` MCP server processes);
  no `/usr/bin/time -v` wrapper and no harness change.
- **Host load (disclosed):** before start (2026-12-28 22:55:48 local /
  03:56:04Z) loadavg `0.92 1.37 0.82`; after finish (04:56:22Z) loadavg
  `2.23 2.06 2.02`; `uptime` before `up 1 day, 12:18, load average: 0,92, 1,37, 0,82`,
  after `up 1 day, 13:19, load average: 2,23, 2,06, 2,02`. A 30 s sampler took
  121 samples during the run: 1-min loadavg `0.92–3.24`, mean `2.13`. In 120/121
  samples the top CPU process was the benchmark itself (`openlore` or
  `openlore-evals` at ~160–200% CPU = the pinned `GOMAXPROCS=2` runnable
  threads); other observed processes were ambient `opencode` runtimes (≤7.3%
  CPU), desktop `cinnamon` (~2.5%) / `msedge` (~2.1%), and a brief
  `flatpak-update`/`flatpak-system` (~13–14% CPU, two samples at
  04:23–04:24Z). No other Orca worker, build or benchmark was detected, and no
  crash/OOM/process kill occurred (all exits 0). The numerical `>1` loadavg is
  self-generated by the benchmark's pinned 2-thread CPU use plus ambient desktop
  activity, not external interference; the run is therefore valid and was not
  repeated.

### Anchor LoCoMo v2 — measured vs baseline and caps

| Metric | Baseline (`embedding-granite-97m-r2-fp32`) | 130 r1 | 130 r2 | Delta r1 / r2 | Cap | Result |
| --- | --- | --- | --- | --- | --- | --- |
| CE five hits (%) | 538 (35.1404) | 538 (35.1404) | 538 (35.1404) | 0 / 0.00 pp | no regression >= 2.0 pp | PASS |
| CE short hits (%) | 723 (47.2240) | 723 (47.2240) | 723 (47.2240) | 0 / 0.00 pp | no regression >= 2.0 pp | PASS |
| CE long hits (%) | 907 (59.2423) | 907 (59.2423) | 907 (59.2423) | 0 / 0.00 pp | no regression >= 2.0 pp | PASS |
| R@1 / R@3 / R@10 | 0.185663 / 0.320407 / 0.484039 | identical | identical | 0.00 pp all | no regression >= 2.0 pp | PASS |
| MRR / nDCG@10 | 0.300032 / 0.332389 | identical | identical | 0.00 pp all | no regression >= 2.0 pp | PASS |
| Runtime | 1898.14 s | 1475.29 s | 1426.56 s | −22.28% / −24.84% | <= 2087.95 s (+10%) | PASS |
| Search p50 | 132.331 ms | 114.807 ms | 113.114 ms | −13.24% / −14.52% | <= 145.564 ms (+10%) | PASS |
| Search p95 | 256.587 ms | 169.924 ms | 163.009 ms | −33.78% / −36.47% | — | — |
| Peak RSS | 1662.01 MiB | 1683.61 MiB | 1689.12 MiB | +1.30% / +1.63% | <= 1911.31 MiB (+15%) | PASS |
| Ingest rate | 3.60 turns/s | 4.64 turns/s | 4.79 turns/s | +28.9% / +33.1% | — | — |

Anchor `complete_evidence` and `ranking` JSON blocks (overall, categories,
conversations) are byte-equivalent to the baseline after parsing (all metric
deltas 0.00 pp; measured noise floor 0; MDE 2.0 pp).

### `evals@v3` — measured vs baseline and caps (2 repeats, identical)

Run id `evals@v3-20261229T0444Z-1a8b595`, commit
`1a8b5950ae1837b216e6c47ecd6df2de83ce08a1` (dirty: false), generated
`2026-12-29T04:44:26Z`. Determinism: `repeats=2`, quality/gate metrics
identical `true`, metrics sha256
`38600682eefb9e714d6938c9db6c51fc2ca0b67912f65bde212178c0db30842c` (same as
baseline).

| Metric | Baseline (`457bf87`) | 130 (`1a8b595`) | Delta | Cap | Result |
| --- | --- | --- | --- | --- | --- |
| B R@1 / R@3 / R@10 | 0.383459 / 0.781955 / 0.864662 | identical | 0.00 pp | no regression >= 2.0 pp | PASS |
| B MRR / nDCG@10 | 0.565924 / 0.640779 | identical | 0.00 pp | no regression >= 2.0 pp | PASS |
| C R@1 / R@3 / R@10 | 0.819549 / 0.857143 / 0.887218 | identical | 0.00 pp | no regression >= 2.0 pp | PASS |
| C MRR / nDCG@10 | 0.842052 / 0.852880 | identical | 0.00 pp | no regression >= 2.0 pp | PASS |
| Quality/group breakdowns (sets, categories, languages, cross-lingual) | — | identical (all deltas 0.00 pp) | 0.00 pp | no regression >= 2.0 pp | PASS |
| Hard gates | leaks 0, expired/future 0, superseded 0, isolation 0, abstention 0, `as_of` 1.000 (32/32), lineage 11/11, context budget 0/20 | identical | flat | flat | PASS |
| Runtime | 2038.67 s | 716.21 s | −64.87% | <= 2242.54 s (+10%) | PASS |
| Search p50 B | 13.0585 ms | 5.671 ms | −56.58% | <= 14.364 ms (+10%) | PASS |
| Search p50 C | 369.173 ms | 153.365 ms | −58.46% | <= 406.090 ms (+10%) | PASS |
| Search p95 B / C | 42.706 / 773.288 ms | 11.179 / 198.489 ms | −73.83% / −74.33% | — | — |
| Peak RSS | 1165.54 MiB (1222152192 B) | **1720.69 MiB** (1804271616 B) | **+47.63%** | <= 1340.37 MiB (+15%) | **FAIL** |
| Ingest | 11.70 items/s | 33.23 items/s (21564 items / 649.02 s) | +184% | — | — |
| Tokens/query B (mean/p50/p95) | 172.2 / 215 / 329 | 172.2 / 215 / 329 | identical | — | — |
| Tokens/query C (mean/p50/p95) | 184.9 / 220 / 326 | 184.9 / 220 / 326 | identical | — | — |
| Cost | US$0.00 | US$0.00 | — | — | — |

Quality/gates/tokens (excluding latency fields) are identical to the baseline
report for both systems B and C across overall and every group breakdown.

### Verdict (pre-registered decision rule)

- **1. Quality: PASS.** No quality metric regresses on either suite (all
  deltas 0.00 pp vs the registered baselines; 2 repeats identical; noise floor
  0; MDE 2.0 pp); all `evals@v3` hard gates flat.
- **2. Resources (D7): FAIL.** Anchor: runtime 1475.29/1426.56 s <= 2087.95 s;
  p50 114.807/113.114 ms <= 145.564 ms; peak RSS 1683.61/1689.12 MiB <= 1911.31
  MiB — PASS. `evals@v3`: runtime 716.21 s <= 2242.54 s; p50 B 5.671 ms <=
  14.364 ms, C 153.365 ms <= 406.090 ms — PASS. `evals@v3` peak RSS **1720.69
  MiB vs baseline 1165.54 MiB = +47.63% > +15% cap of 1340.37 MiB — FAIL.**
- **3. Disposition: FAIL** (one-shot run, valid, no automatic retry under this
  pre-registration). Issue #19 stays open; the canonical table stays at the
  `457bf87` baseline; the canonical-row rollover remains blocked; any fix or
  further re-measure requires a new pre-registration and owner decision.

### Deliverable reports

- `internal/bench/locomo/reports/locomo-retrieval-v2-130-p1-r1.{json,md}`
- `internal/bench/locomo/reports/locomo-retrieval-v2-130-p1-r2.{json,md}`
- `internal/evals/reports/evals-v3/evals@v3-20261229T0444Z-1a8b595.{json,md}`
- Append-only row added to `internal/evals/reports/evals-v3/HISTORY.md`.

Outcome posting on issue #19 is left to the coordinator/Gaspy (worker does not
push or post). No edits to prior reports, contract, canonical table or engine
code.
