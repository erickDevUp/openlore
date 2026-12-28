# OpenLore evaluation contract

Status: contract approved by Missy | AI Evals (this PR); owner decisions D1–D7
recorded 2026-12-26.
Applies to retrieval-only eval suites under `internal/evals/` and external
benchmark adoptions tracked in `docs/design/evals/canonical-table.md`.

## Scope and purpose

- Evals exist to decide whether an engine feature is accepted or rejected.
  They are not vanity dashboards or ranking tables.
- Engine features are evaluated with **retrieval-only** evals. Full-system
  benchmarks (with an answerer/reader LLM) are a separate track and are never
  mixed with retrieval-only figures in one comparison or one verdict.
- Every reported number must come from a committed report produced by a
  committed runner. No hand-edited figures.

## Anti-inflation (anti-humo) admission checklist (blocking)

"Humo" is smoke: a result that looks impressive but has no verifiable
evidence behind it. Every suite or benchmark enters the canonical table only
if it satisfies all eight items:

1. **Pre-registered decision rule** — metric, delta (MDE) and absolute gate are
   committed *before* the first measured run.
2. **Measured noise floor** — at least 2 runs on the same commit and dataset;
   the noise floor must be smaller than the effect the suite is meant to decide
   (this defines the minimum detectable effect, MDE).
3. **Scope** — retrieval-only for engine features; full-system benchmarks stay
   separate and are never mixed.
4. **Re-runnable on a neutral snapshot** — pinned dataset SHA, reproducible
   download, raw data outside the repo.
5. **Negative controls** — a broken build (scope filter off, `as_of` off, no
   retrieval) must lose or fail gates; leak and abstention gates included.
6. **Cost** — minutes and budget stated; under roughly US$2–3 per run, US$0 for
   retrieval-only.
7. **Immutable reports + HISTORY row + one canonical-table cell** — each run
   writes a new immutable report, appends one HISTORY row and fills one cell in
   the canonical table.
8. **Fixed legend** — states clearly whether the protocol is `official` or a
   `retrieval-only (adapted)` variant, and which embedder was used.

### Headroom check before freezing (pre-freeze)

On the dry run before freezing a suite, no B or C reference system may saturate
any category: Recall@10 or MRR must stay below 0.97 in every category. If a
reference system saturates a category, add hard cases before freezing. Never
tune a case after measuring to improve a number.

## Audition protocol (new benchmarks)

Before a new external benchmark is adopted:

- The dataset is downloaded to an ignored cache outside the repo:
  `$XDG_CACHE_HOME/openlore-bench/<name>/`. Commit and SHA are pinned in the
  adapter; the dataset is never committed.
- Harness: Go standard library + `internal/evals`.
- Three systems: main hybrid (granite fp32), lexical-only, and a broken build
  (negative control per D5).
- At least 2 repeats to measure the noise floor.
- Metric must be independent of the reader model (for retrieval-only
  adaptation); any reader-LLM step is outside the gate and reported
  separately.
- Reproduce at least one published baseline. If it cannot be reproduced,
  declare why and cap the verdict (at most `gate-only`).
- **Published baseline reproduction:** the required published-baseline reproduction must be a vendor-independent, blind published baseline (e.g. deterministic BM25/reranker or re-scoring published hits). A vendor-tuned or non-blind baseline (e.g. a package tuned on the benchmark's test set) may be reported as a labelled reference but does not count as the mandatory published reproduction.
- **Budget probe before running:** before running any deciding system or benchmark whose projected cost or time could exceed the approved cap, run a fixed-sample deterministic probe and publish the projection per repeat/set; if the projection exceeds the cap, do not launch the full run. Probe evidence is an immutable report; a retry under a larger budget or time cap requires new pre-registration.
- Measure real adapter cost: time, peak RSS, disk.
- Record the verdict in `docs/design/evals/auditions/<name>.md` as one of:
  - `enter` — admitted to the canonical table;
  - `gate-only` — kept only as a gate or diagnostic, never as a headline row;
  - `discard` — stays only in the audition document.

Only `enter` suites/benchmarks get a canonical-table row.

## Report layout and canonical table

- Own eval suites and new admitted benchmark canonical runs live in
  `internal/evals/reports/<benchmark>/` (with `HISTORY.md`).
- Existing external benchmark folders keep their historical location
  (`internal/bench/locomo/reports/`, `internal/bench/longmemeval/reports/`)
  and are not moved; the LoCoMo anchor report stays where it is.
- Audition evidence may be committed under the benchmark adapter folder
  (`internal/bench/<name>/reports/`) before admission, with the verdict in
  `docs/design/evals/auditions/<name>.md`; once `enter`, canonical runs go to
  `internal/evals/reports/<benchmark>/`.
- Reports are immutable: `<run-id>.json` and `<run-id>.md`, where
  `run-id = <suite>@<version>-<YYYYMMDDThhmmZ>-<sha7>`. Every run writes a new
  file; a committed report is never edited or overwritten. A correction is a
  new report with a new run-id.
- `HISTORY.md` in each folder is append-only, **newest row at the bottom**
  (read it bottom-up). Columns: date, run-id, engine commit, agent, embedder,
  headline metrics, speed, tokens/query, cost, verdict against the
  pre-registered rule, report file. Speed ingest rate unit is per suite:
  turns/s in LoCoMo, records or seeds/s in own evals.
- `docs/design/evals/canonical-table.md` holds the single canonical table for
  all admitted (`enter`) suites/benchmarks.
- Existing reports (`internal/evals/reports/v1-baseline.*`,
  `v1.1-baseline.*`) and the LoCoMo/LongMemEval reports are a historical
  archive: do not move or edit them; historical metadata paths stay as
  generated. The `v2-*` evals dataset and reports are added by the evals-v2
  infrastructure PR (PR #7, branch `erickdevup/evals-v2`) and are not present
  on main until that PR lands.
- **Fixed-anchor exemption:** the LoCoMo v2 + granite fp32 anchor is the
  owner-agreed fixed market-comparison base row. It is grandfathered/exempt
  from the `enter` audition and admission checklist requirements because it
  predates this contract (no `enter` audition, no pre-registered rule, no
  2-run noise floor, no HISTORY row). Any new anchor re-run follows the normal
  rules (new report + HISTORY).

## Mandatory metrics in every report

- **Quality**: Recall@1/3/10, MRR, nDCG@10, and gates (leaks=0, abstention,
  `as_of`, lineage).
- **Speed**: search p50/p95, total runtime, ingest rate (turns/s in LoCoMo;
  records or seeds/s in own evals), peak process RSS.
- **Tokens returned per query**: mean / p50 / p95, estimated as `chars/4`
  (documented in the legend).
- **Monetary cost**: US$0 in retrieval-only runs. When an LLM is involved,
  report model, unit price, total cost and the run-id that incurred it.

## Shared multi-agent bank rule

OpenLore assumes one local shared bank for all agents: no per-agent ACLs,
keys or private scopes.

- Isolation is enforced at **bank level** (separate/forbidden bank) and by
  record tags `agent`, `session`, `project`.
- Every agent may read and write everything in the shared bank.
- Every suite legend declares this semantics.
- Isolation cases are evaluated against this semantics: separate bank + tag
  filter + positive cross-agent cases — never against private permissions.

## Own evals `evals@v3` pre-registered rules

Per approved D1/D2:

- 180 cases in 5 sets:
  - `retrieval-core` — 45
  - `temporal` — 40
  - `updates-lineage` — 40
  - `isolation-scope` — 35
  - `efficiency-context` — 20
- At least 15% negative cases.
- Schema v2 is reused, with an optional `difficulty` field.
- Deterministic graders plus reference oracle; no LLM judge.
- Embedder for system C and the v3 baseline: granite fp32
  (`ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`).
  `intfloat/multilingual-e5-small` is out of `evals@v3` (D2).
- Hard gates: leaks=0, `as_of` accuracy >= 0.95, lineage >= 0.95, abstention,
  scope isolation.
- Acceptance rule: ΔMRR or ΔRecall@10 overall >= +2 pp (n=180; 1 case =
  0.56 pp; deterministic noise floor 0, verified with 2 identical runs), or
  +2 cases in a category without regression elsewhere.
- Reject if any hard gate fails or any category regresses >= 2 pp.
- Headroom target at freeze: system C overall between 0.70 and 0.90, and no
  B/C category >= 0.97.
- `v1`, `v1.1` and `v2` remain frozen archives. The `v2` dataset and reports
  are added by the evals-v2 infrastructure PR (PR #7, branch
  `erickdevup/evals-v2`) and are not present on main until that PR lands;
  `v2` is saturated per that PR's
  `internal/evals/reports/v2-baseline.md` (B R@10 .943 vs C 1.000) and is not
  a current gate.

### `evals@v3` report — required sections

Missy requires these sections to accept the `evals@v3` report:

- **Dataset**: `dataset@version`, manifest sha256 and per-file sha256.
- **Engine**: engine commit.
- **Embedder**: model id, dim and the actual `onnx` file reported by the runner.
- **Config**: `top_k=10`, `context_tokens=800`.
- **Systems**: A / B / C.
- **Tables**: overall, by set, by category, by language, cross-lingual.
- **Gates**: leaks, `as_of`, lineage, abstention, scope.
- **Speed**: search p50/p95, total runtime, ingest t/s, peak RSS (runner process
  `VmHWM`).
- **Tokens/query**: mean / p50 / p95 (`chars/4`).
- **Noise@10** and **cost**: US$0.
- **Determinism**: 2 runs with exact diff of rankings, ids, leaks and gates
  (never latencies) + MDE / noise floor.

`-repeat 2` is mandatory for the v3 baseline/gate run. The manifest uses
`dataset: "evals"` and `version: "v3"` so the run-id is
`evals@v3-<YYYYMMDDThhmmZ>-<sha7>`.

Report legend must declare both rules:

- In `evals@v3`, `expected_fail` is NOT used to hang a case off gate; all 180
  cases follow the normal rule. If one ever appeared it is a documented
  non-gate gap and does not count as a negative.
- `as_of` accuracy counts only cases with non-empty `expected_ids`
  (`expect_empty` cases with `as_of` are covered by abstention).

## Queued experiments (items 122 and 123)

Status (amended 2026-12-28 before any run): 118/119/120/121 are complete; item 118 closed with zero `enter` rows for audited external benchmarks (PrecisionMemBench = `discard`; MemoryAgentBench, recall-eval, LoCoMo-Conv = `gate-only`). The canonical retrieval references available are the fixed anchor `locomo@v2` (LoCoMo v2 + granite fp32) and `evals@v3` (own suite, `enter` via item 120; final baseline report `evals@v3-20261228T1431Z-457bf87`). Owner gave OK (2026-12-28) to run 122 then 123. `gate-only` suites are diagnostic only: reported, never a criterion.

Hook point/order: `118/119/120/121 -> 122 -> 123`.

`MDE` = max(0.02, measured noise floor across the 2 repeats of that suite/run); `evals@v3` keeps its pre-registered acceptance rule (`ΔMRR` or `ΔRecall@10` overall >= +2 pp; deterministic noise floor 0).

### 122 — re-test of discarded packages

Three independent sub-experiments, each with a pre-registered rule. Same base commit `3e63250`, same embedder (granite fp32) and same config for every variant; 2 repeats per variant. Datasets: the anchor `locomo@v2` + granite fp32 (fixed anchor; report committed in `9604023`, generated `2026-12-25T01:48:40Z`, openlore `dev`, binary sha256 `c85f134bb9b138d053a0746a4bea6ddb22923110994c37e4d7354f537bc7e1ff`; `3e63250` is the queued re-run base commit, not the anchor report commit) and `evals@v3` (final baseline `evals@v3-20261228T1431Z-457bf87`). `gate-only` suites are diagnostic only. Trigger for 122: owner authorization (2026-12-28) with the anchor and `evals@v3` rows present in the canonical table.

**A — full-match first.** Reserve the first half of `limit` for all-terms matches. Accept if it improves >= MDE on >= 1 of: anchor LoCoMo v2 + granite fp32, `evals@v3`, without >= MDE regression on the other suite or in `evals@v3` gates; discard if it is a no-op again. One run only.

**B — query-writer keywords + `memory_search` tool text.** Accept only on default hybrid + granite fp32 if:
1. hard gates pass and `evals@v3` has no >= MDE regression;
2. anchor LoCoMo v2 + granite fp32 does not regress and improves >= MDE;
3. `evals@v3` improves >= MDE and none regresses >= MDE;
else reject. Risk note: this changes the published tool text (a contract other clients consume) — if adopted it requires native review + owner approval.

**C — FTS5 v3 branch** `discarded/openlore-fts5-v3` @ `b4213d1`. Accept if:
1. all `evals@v3` hard gates hold — 0 leaks and no regression in lineage/`as_of`/isolation;
2. the anchor improves >= MDE without regression;
3. `evals@v3` improves >= MDE and none regresses >= MDE on the anchor or `evals@v3`;
4. diagnostic guardrail LongMemEval subset30 (D6): register the value; if it drops > 10 pp vs main, adoption is blocked and goes to the owner decision (diagnostic veto, not a gate). If the guardrail fires but the rest passes, the verdict is `gate-only` (not default) until the owner decides.

### 123 — no embedding-model search re-opened

**P1 — parity.** Current engine/default (granite fp32 hybrid) vs registered baseline (anchor `locomo@v2` + granite fp32 row and `evals@v3` row `evals@v3-20261228T1431Z-457bf87`) across the anchor and `evals@v3` (`gate-only` suites reported as diagnostic only, not criteria), 2 repeats: PASS if quality is within noise (no metric regresses >= MDE) and p50 and runtime are <= +10%, peak RSS <= +15% vs baseline (D7). Exceeding tolerance blocks the canonical-row rollover and opens a regression. FAIL -> report + issue; the canonical row does not advance.

**P2 — bounded diagnostic of the hybrid vs lexical gap** (H1 dense-only vs lexical vs hybrid; H2 RRF/weights/threshold; H3 chunking/truncation): fixed grid <= ~8 configs, cached datasets, CPU, US$0. A H2/H3 lever is adopted only if it improves >= MDE vs default hybrid on the anchor or on `evals@v3`, with no >= MDE regression anywhere including `evals@v3`, and flat hard gates. Diagnostic-only findings are not adopted.

## Recorded owner decisions (2026-12-26)

- **D1** — Approve 180 cases in 5 sets (>= 15% negatives, headroom C 0.70–0.90,
  pre-freeze check).
- **D2** — Granite fp32 in `evals@v3` too (system C and v3 baseline;
  `embedder=granite fp32` in reports and table; e5-small out of v3).
- **D3** — Approve up to US$2 one-time to reproduce MemoryAgentBench's
  published baseline (reader LLM, outside the gate; if not reproduced,
  MemoryAgentBench is `gate-only` at most).
- **D4** — Confirm isolation = separate bank + tags `agent`/`session`/`project`
  + positive cross-agent cases, no private ACLs.
- **D5** — Approve negative control without `as_of`/scope: broken build =
  retrieval off/recency-only ≈ 0; lexical-only as a separate ablation.
- **D6** — Approve LongMemEval subset30 guardrail for 122-C (diagnostic veto
  > 10 pp vs main; blocks adoption and returns to the owner; if the rest
  passes it stays `gate-only`).
- **D7** — Parity tolerance p50/runtime <= +10%, peak RSS <= +15% vs baseline;
  exceeding blocks the canonical-row rollover.

Deviation notes accepted with the design:

- pre-freeze headroom check;
- MemoryAgentBench split into LME(S*) (`gate-only`) vs FactConsolidation
  SH/MH 6k/32k (`enter` candidate);
- explicit `Protocol` and `Embedder` columns in the canonical table;
- the pre-contract LoCoMo v2 + granite fp32 anchor is exempt from the `enter`
  audition and checklist requirements as the fixed base row (see fixed-anchor
  exemption above).
