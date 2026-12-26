# evals@v3 reports — HISTORY

Append-only log (newest row at the bottom) per
`docs/design/evals/contract.md`. Reports are immutable `<run-id>.{json,md}`;
a correction is a new report with a new run-id.

| date | run-id | engine commit | agent | embedder | headline metrics | speed | tokens/query | cost | verdict against pre-registered rule | report file |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 2026-12-26 (generated 2026-12-26T16:15:19Z) | `evals@v3-20261226T161519Z-b5a3402` | `b5a3402fbde5d1dfb10d84958e8108900d1f99f5` | opencode (deepseek-v4.1-flash) | `ibm-granite/granite-embedding-97m-multilingual-r2` fp32 (`onnx/model.onnx`, dim 384) | pre-freeze dry-run, 180 cases (133 ranking): B R@1 0.383 / R@3 0.782 / R@10 0.865 / MRR 0.566 / nDCG@10 0.641; C R@1 0.729 / R@3 0.767 / R@10 0.797 / MRR 0.752 / nDCG@10 0.763; determinism 2 repeats identical | runtime 3994.56 s; ingest 6.09 items/s (21564 items / 3541.22 s); peak RSS 1025.7 MiB; search p50/p95 B 17.767/128.087 ms, C 908.272/2266.818 ms | mean/p50/p95 B 172.2/215.0/329.0, C 184.5/219.0/326.0 (chars/4) | US$0 | **Baseline gate RED on C `as_of`:** C `as_of_accuracy` 0.625 (20/32 < 0.95), B 1.000 (32/32); lineage 11/11 both; all gate counters 0; headroom targets matched (C overall 0.70–0.90, no category >= 0.97); rejection rule C vs B: overall R@10 -6.8 pp and `procedencia` regressions | `internal/evals/reports/evals-v3/evals@v3-20261226T161519Z-b5a3402.md` (`.json` alongside; measured code b5a3402, dataset frozen at e740a04 with matching manifest/bytes) |
