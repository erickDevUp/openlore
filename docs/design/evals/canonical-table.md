# Canonical evaluation table

Single canonical table for admitted (`enter`) suites and benchmarks. Rules and
admission checklist: [`contract.md`](contract.md). Audition verdicts live in
`docs/design/evals/auditions/<benchmark>.md`.

| suite@version | protocolo | dataset SHA | embedder | system | headline metric | negative gates | search p50/p95 | runtime | ingest t/s | peak RSS | tokens/query mean/p50/p95 | cost | report | date |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `locomo@v2` | retrieval-only adapted | `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4` | `ibm-granite/granite-embedding-97m-multilingual-r2` fp32 (`onnx/model.onnx`, dim 384) | hybrid (FTS5 + granite fp32 + RRF) | complete-evidence long 59.24% / short 47.22% / five 35.14% (n=1531); ranking R@1 0.1857, R@10 0.4840, MRR 0.3000 (n=1536) | n/a (not reported in this report; category 5 excluded) | 132.331 / 256.587 ms | 1898.14 s | 3.60 | 1662.01 MiB | n/a (not reported in this report) | US$0 | `internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.md` | 2026-12-25 |

## Legend

- **suite@version** — fixed suite/benchmark name and version. This table
  currently holds only the fixed anchor: LoCoMo v2 + granite fp32 (dataset
  `locomo10`, snap-research/locomo @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`,
  raw dataset URL recorded in the report). `evals@v3` and admitted new
  benchmarks get rows when item 120 executes their runs.
- **protocolo** — `official` or `retrieval-only adapted`. The anchor row is
  `retrieval-only adapted` (complete-evidence rules, no LLM answerer/judge;
  not LoCoMo QA F1).
- **dataset SHA** — SHA-256 of the raw dataset file, copied from the committed
  report metadata.
- **embedder** — model actually loaded for that row, with precision and file.
- **system** — retrieval system configuration measured in the report.
- **negative gates** — leaks / abstention / `as_of` / lineage gate results.
  `n/a` means the report does not report them.
- **tokens/query mean/p50/p95** — delivered context tokens estimated as
  `chars/4` over returned top-k text (the convention used by
  `internal/evals`); `n/a` means not reported.
- **cost** — retrieval-only runs are US$0; runs involving an LLM report model,
  price, total and run-id.
- **Only `enter` suites/benchmarks get a row**; `gate-only` stays as a gate or
  diagnostic, `discard` stays only in its audition document.
- **Reports are immutable**: each run writes a new
  `internal/evals/reports/<benchmark>/<run-id>.{json,md}` file;
  `HISTORY.md` is append-only with the **newest row at the bottom**.
- **Shared multi-agent bank semantics**: one local shared bank, isolation at
  bank level (separate/forbidden bank) and by tags `agent`/`session`/`project`;
  no per-agent ACLs, keys or private scopes.
- **Metrics source for this row**: committed
  `internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.{md,json}`
  (generated `2026-12-25T01:48:40Z`).
