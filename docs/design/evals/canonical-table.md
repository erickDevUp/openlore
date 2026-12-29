# Canonical evaluation table

Single canonical table for admitted (`enter`) suites and benchmarks. Rules and
admission checklist: [`contract.md`](contract.md). Audition verdicts live in
`docs/design/evals/auditions/<benchmark>.md`.

| suite@version | Protocol | dataset SHA | Embedder | system | headline metric | negative gates | search p50/p95 | runtime | ingest t/s | peak RSS | tokens/query mean/p50/p95 | cost | report | date |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `locomo@v2` | retrieval-only (adapted) | `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4` | `ibm-granite/granite-embedding-97m-multilingual-r2` (fp32) | hybrid (FTS5 + granite fp32 + RRF) | complete-evidence long 59.24% / short 47.22% / five 35.14% (n=1531); ranking R@1 0.1857, R@10 0.4840, MRR 0.3000 (n=1536) | n/a | 132.331 / 256.587 ms | 1898.14 s | 3.60 | 1662.01 MiB | n/a | US$0 | `internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.md` | 2026-12-25 |
| `evals@v3` | retrieval-only (adapted) | `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211` | `ibm-granite/granite-embedding-97m-multilingual-r2` (fp32) | hybrid (FTS5 + granite fp32 + RRF k=20) | C overall R@1 0.820 / R@3 0.857 / R@10 0.910 / MRR 0.845 / nDCG@10 0.861 (180 cases, 133 ranking) | leaks 0; expired/future 0; superseded 0; isolation 0; abstention 0; `as_of` 1.000 (32/32); lineage 11/11; context-budget 0/20 | 161.692 / 214.883 ms | 762.29 s | 31.25 records/s | 1732.3 MiB | 184.6 / 220.0 / 326.0 | US$0 | `internal/evals/reports/evals-v3/evals@v3-20261229T1849Z-3b3ec2e.md` | 2026-12-29 |

## Legend

- **suite@version** — fixed suite/benchmark name and version. This table
  holds the fixed anchor (LoCoMo v2 + granite fp32, dataset `locomo10`,
  snap-research/locomo @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`, raw
  dataset URL recorded in the report) and `evals@v3`, the own synthetic
  retrieval-only suite of 180 cases (not an external benchmark) admitted
  through item 120's pre-registered gate run. The `evals@v3` row is system C
  hybrid (headline); system B lexical stays as baseline in the report and
  `HISTORY.md`. The row was rolled over to the paired-PASS candidate report
  `evals@v3-20261229T1849Z-3b3ec2e` (commit `3b3ec2e`) per item 130's
  pre-registered disposition (`docs/design/evals/experiments-130-paired.md`);
  the prior `457bf87` baseline report/rows stay immutable as history.
- **Protocol** — `official` or `retrieval-only (adapted)`. Both rows are
  `retrieval-only (adapted)`: the anchor uses complete-evidence rules (no LLM
  answerer/judge; not LoCoMo QA F1), and `evals@v3` is retrieval-only with
  deterministic graders and a reference oracle (no LLM judge).
- **dataset SHA** — SHA-256 of the raw dataset file, copied from the committed
  report metadata. For `evals@v3` the cell is the frozen dataset sha256
  (`metadata.dataset.sha256`, SHA-256 over the five JSONL files); the manifest
  sha256 `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`
  (`metadata.dataset.manifest_sha256`) is recorded separately in the report,
  with matching per-file hashes.
- **Embedder** — model actually loaded for that row as `name (precision)`:
  `ibm-granite/granite-embedding-97m-multilingual-r2 (fp32)` (or `e5-small` for
  historical archive rows). Both reports record `onnx/model.onnx`, dim 384.
- **system** — retrieval system configuration measured in the report. The
  `evals@v3` row measures system C hybrid with owner-approved H2-K20 RRF k=20
  (PR #21 merge `153f56d`) at candidate commit `3b3ec2e`; the anchor row's
  system description is unchanged (historical `locomo@v2` report).
- **negative gates** — leaks / abstention / `as_of` / lineage gate results.
  The LoCoMo v2 + granite fp32 anchor is the fixed market-comparison anchor
  agreed by the owner (accepted as the base row); its negative control is the
  lexical-only / published SQLite FTS5 baseline, and it has no leak gates
  because LoCoMo has no forbidden cases (`n/a`). The `evals@v3` row reports
  system C's gates (all counters 0, `as_of` 1.000 32/32, lineage 11/11);
  system B reports identical gate values.
- **tokens/query mean/p50/p95** — delivered context tokens estimated as
  `chars/4` over returned top-k text (the convention used by
  `internal/evals`). `n/a` for the anchor row because the committed report is
  immutable and predates the contract; any backfill would be a new report and
  a new row. The `evals@v3` cell is system C's overall
  `context_tokens_mean/p50/p95`.
- **cost** — retrieval-only runs are US$0; runs involving an LLM report model,
  price, total and run-id.
- **Only `enter` suites/benchmarks get a row**; `gate-only` stays as a gate or
  diagnostic, `discard` stays only in its audition document. New audited
  benchmarks have no rows: PrecisionMemBench is `discard`; LoCoMo-Conv,
  MemoryAgentBench and recall-eval are `gate-only`. **Fixed-anchor
  exemption:** the LoCoMo v2 + granite fp32 anchor is the owner-agreed fixed
  market-comparison base row, grandfathered/exempt from the `enter` audition
  and checklist requirements because it predates the contract; any new anchor
  re-run follows the normal rules (new report + HISTORY). `evals@v3` enters
  the table via item 120 as an own suite, not an external audition.
- **Reports are immutable**: each run writes a new
  `internal/evals/reports/<benchmark>/<run-id>.{json,md}` file;
  `HISTORY.md` is append-only with the **newest row at the bottom**.
- **Shared multi-agent bank semantics**: one local shared bank, isolation at
  bank level (separate/forbidden bank) and by tags `agent`/`session`/`project`;
  no per-agent ACLs, keys or private scopes.
- **Metrics sources for these rows**: the LoCoMo anchor from committed
  `internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.{md,json}`
  (generated `2026-12-25T01:48:40Z`); `evals@v3` from committed
  `internal/evals/reports/evals-v3/evals@v3-20261229T1849Z-3b3ec2e.{md,json}`
  (generated `2026-12-29T18:49:09Z`; commit `3b3ec2e`, dataset sha256
  `f77760bf...` and manifest sha256 `5b9031c6...`, 2 repeats deterministic,
  US$0), with the append-only row in
  `internal/evals/reports/evals-v3/HISTORY.md`. Rollover basis: item 130
  paired P1 D7 PASS (`docs/design/evals/experiments-130-paired.md`; issue #19
  closed) — no regression vs the immutable `457bf87` baseline
  (`internal/evals/reports/evals-v3/evals@v3-20261228T1431Z-457bf87.{md,json}`):
  R@1/R@3 unchanged, R@10 0.887218→0.909774 (+2.26 pp), MRR
  0.842052→0.845477 (+0.34 pp), nDCG@10 0.852880→0.860546 (+0.77 pp), B
  unchanged, hard gates flat.
