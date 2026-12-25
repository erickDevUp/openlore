# Embedding model comparison: granite-embedding-97m-multilingual-r2 vs multilingual-e5-small

- Generated (UTC): `2026-12-24`
- Default model (unchanged): `intfloat/multilingual-e5-small`
- Candidate: `ibm-granite/granite-embedding-97m-multilingual-r2`
- Companion structured data: [`embedding-granite-97m-vs-e5-small.json`](embedding-granite-97m-vs-e5-small.json)
- Scope: retrieval-only Spanish v1.1 evals (systems A/B/C), LoCoMo v2 (complete-evidence rules), and LoCoMo v3 (same rules/presentation as the v3 scratch build from `b4213d1`). All real runs were sequential on one host.

## Artifacts and configuration

| Model | Repository | Revision | ONNX file | ONNX SHA-256 | ONNX bytes (MiB) | Cache dir bytes (MiB) | Dims | Pooling / prefixes |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| e5-small | `intfloat/multilingual-e5-small` | not pinned in descriptor | `onnx/model.onnx` | `ca456c06b3a9505ddfd9131408916dd79290368331e7d76bb621f1cba6bc8665` | 470,268,510 (448.48) | 487,352,505 (464.78) | 384 | mean; `query: ` / `passage: ` |
| granite-97m-r2 | `ibm-granite/granite-embedding-97m-multilingual-r2` | `d0638e6c9b1f30388df3fd3187951b547c422883` | `onnx/model_quint8_avx2.onnx` | `a6022dd8220ea6f6595562a1328ee216f4a94faa55362f2f4747c80f1e78772e` | 98,247,878 (93.70) | 123,564,810 (117.84) | 384 | cls; no prefixes |

Granite ran with the first available registry ONNX candidate (`model_quint8_avx2.onnx`, quantized), while e5-small ran its fp32 `model.onnx`: this compares the models as configured by the registry, not at equal numeric precision. Model cache: `/tmp/opencode/openlore-models` (never in the repository). Dataset `locomo10.json` sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`; Qwen3-0.6B tokenizer sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`.

**Harrier candidate:** skipped. No ONNX artifacts were available in this environment, and `torch`/`optimum` were not installed; no conversion was attempted.

## Provenance and commands

- Main worktree branch `erickDevUp/openlore-embedding` at `c5813a15562d9fe2a2098e2ed3a4ed20c0a990db` (parent of the report commit).
- Binaries: `openlore` sha256 `002ce9b25d366dfe5087e7b6dff66d08fab47aaebd4b0e4b1660eff72e4aab2c`, `openlore-bench` `0b1be73553e1564654c9158d116cd297a461ba9507cd85f44ba23e536cd39bcf`, `openlore-evals` `bfa32662aceebd59bb4c81fe69783e188b2fa77760f0126be5a212183e79fd18`.
- LoCoMo v3 scratch: `/tmp/opencode/openlore-embedding-v3`; base `b4213d1`; cherry-picked `5b87ad1`, `8d2b7a3`, `c5813a1` onto base; run binary (before test-only commit) sha256 `98b95c2ef6a4f3f9b9ce72e1132c4ab6bc005a4ca0d3d3349e285705b1fecdd8`. Scratch HEAD `c7aafa3` is identical for non-test sources; its rebuild differs only by the embedded Go VCS stamp.
- Environment for all runs: `CGO_ENABLED=0 GOMAXPROCS=2 TMPDIR=/tmp/opencode OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models`; every run wrapped in `/usr/bin/time -v`.

Representative commands (all outputs are new files; no historical report was overwritten):

```sh
# builds
CGO_ENABLED=0 GOMAXPROCS=2 go build -o /tmp/opencode/embedding-ab/bin/openlore ./cmd/openlore
CGO_ENABLED=0 GOMAXPROCS=2 go build -o /tmp/opencode/embedding-ab/bin/openlore-evals ./cmd/openlore-evals
CGO_ENABLED=0 GOMAXPROCS=2 go build -o /tmp/opencode/embedding-ab/bin/openlore-bench ./cmd/openlore-bench

# evals (e5 control then granite)
openlore-evals -cases internal/evals/datasets/v1.1/cases.jsonl -out internal/evals/reports \
  -name v1.1-embedding-e5-small -systems A,B,C -format json,md
openlore-evals -cases internal/evals/datasets/v1.1/cases.jsonl -out internal/evals/reports \
  -name v1.1-embedding-granite-97m-r2 -systems A,B,C -model ibm-granite/granite-embedding-97m-multilingual-r2 -format json,md

# LoCoMo v2 (e5 control then granite)
openlore-bench locomo-v2 --openlore <openlore> --dataset /tmp/opencode/locomo-inspect/locomo10.json \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --out-json internal/bench/locomo/reports/locomo-retrieval-v2-embedding-e5-small.json \
  --out-md internal/bench/locomo/reports/locomo-retrieval-v2-embedding-e5-small.md
openlore-bench locomo-v2 ... --model ibm-granite/granite-embedding-97m-multilingual-r2 \
  --out-json internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2.json \
  --out-md internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2.md

# LoCoMo v3 scratch binary, same flags with locomo-v3 and new v3 report paths
openlore-bench locomo-v3 --openlore <v3-openlore> --dataset /tmp/opencode/locomo-inspect/locomo10.json \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --out-json internal/bench/locomo/reports/locomo-retrieval-v3-embedding-e5-small.json \
  --out-md internal/bench/locomo/reports/locomo-retrieval-v3-embedding-e5-small.md
openlore-bench locomo-v3 ... --model ibm-granite/granite-embedding-97m-multilingual-r2 \
  --out-json internal/bench/locomo/reports/locomo-retrieval-v3-embedding-granite-97m-r2.json \
  --out-md internal/bench/locomo/reports/locomo-retrieval-v3-embedding-granite-97m-r2.md
```

## e5 controls reproduce committed baselines

- **v1.1 evals e5 control:** system metrics match committed `v1.1-baseline` exactly (ignoring host-dependent latency); `leaks=0`; system C model file `onnx/model.onnx`.
- **LoCoMo v2 e5 control:** complete evidence `five/short/long = 457/662/877`; ranking `R@1/R@3/R@10/MRR/nDCG = 0.1340/0.2606/0.4241/0.2399/0.2737`; 1,531/1,536 questions and the same 9 exclusions — exact match to `locomo-retrieval-v2`.
- **LoCoMo v3 e5 control:** complete evidence `567/767/1021`; ranking `0.1347/0.3117/0.5114/0.2702/0.3166`; 1,531/1,536 questions — exact match to the `b4213d1` v3 baseline numbers.

## Quality — Spanish v1.1 evals (system C hybrid; A/B unchanged)

| Group | Model | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| Overall (70 cases) | multilingual-e5-small | 0.7500 | 0.9091 | 0.9394 | 0.8328 | 0.8594 |
| Overall (70 cases) | granite-embedding-97m-multilingual-r2 | 0.6894 | 0.8636 | 0.9545 | 0.7888 | 0.8289 |
| en (22 cases) | multilingual-e5-small | 0.8636 | 0.9091 | 0.9545 | 0.8955 | 0.9099 |
| en (22 cases) | granite-embedding-97m-multilingual-r2 | 0.8182 | 0.9091 | 0.9545 | 0.8712 | 0.8917 |
| es (48 cases) | multilingual-e5-small | 0.6932 | 0.9091 | 0.9318 | 0.8015 | 0.8342 |
| es (48 cases) | granite-embedding-97m-multilingual-r2 | 0.6250 | 0.8409 | 0.9545 | 0.7476 | 0.7974 |
| cross-lingual (15 cases) | multilingual-e5-small | 0.4667 | 0.9333 | 1.0000 | 0.7022 | 0.7782 |
| cross-lingual (15 cases) | granite-embedding-97m-multilingual-r2 | 0.4667 | 0.8667 | 1.0000 | 0.6833 | 0.7628 |

### v1.1 system C by category

| Category | e5 R@1 | granite R@1 | e5 MRR | granite MRR | e5 nDCG@10 | granite nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| aislamiento | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 |
| continuidad | 0.8333 | 0.8333 | 0.8667 | 0.8611 | 0.8978 | 0.8927 |
| decisiones | 0.8571 | 0.7143 | 0.9286 | 0.8571 | 0.9473 | 0.8946 |
| detalles_exactos | 0.8750 | 0.8750 | 0.9375 | 0.9375 | 0.9539 | 0.9539 |
| hechos_directos | 0.7500 | 0.7500 | 0.8542 | 0.8438 | 0.8914 | 0.8827 |
| kb | 0.6905 | 0.5476 | 0.7825 | 0.6815 | 0.8119 | 0.7444 |
| procedencia | 0.4000 | 0.4000 | 0.5000 | 0.5000 | 0.5262 | 0.5262 |
| temporal_contradiccion | 0.6667 | 0.6667 | 0.8333 | 0.8056 | 0.8770 | 0.8552 |

B lexical control is identical across both runs (overall R@1/R@3/R@10/MRR/nDCG = 0.659/0.758/0.803/0.716/0.737); A is empty. Granite is slower and mostly lower quality on v1.1 (overall Recall@1 −6.1 pp, MRR −0.044, nDCG@10 −0.031; only Recall@10 is slightly higher, 0.955 vs 0.939). Cross-lingual Recall@1/R@10 ties e5, with lower Recall@3 and MRR.

## Quality — LoCoMo v2 and v3 (1,531 complete-evidence questions; ranking on 1,536)

| Benchmark | Model | five | short | long | R@1 | R@3 | R@10 | MRR | nDCG@10 | mean / p50 / p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| LoCoMo v2 | multilingual-e5-small | 457 (29.85%) | 662 (43.24%) | 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 | 121.9 / 108.7 / 228.6 |
| LoCoMo v2 | granite-embedding-97m-multilingual-r2 | 539 (35.21%) | 717 (46.83%) | 911 (59.50%) | 0.1837 | 0.3140 | 0.4807 | 0.2994 | 0.3300 | 467.1 / 449.5 / 691.8 |
| LoCoMo v3 | multilingual-e5-small | 567 (37.03%) | 767 (50.10%) | 1021 (66.69%) | 0.1347 | 0.3117 | 0.5114 | 0.2702 | 0.3166 | 144.2 / 129.7 / 251.4 |
| LoCoMo v3 | granite-embedding-97m-multilingual-r2 | 632 (41.28%) | 825 (53.89%) | 1055 (68.91%) | 0.1782 | 0.3716 | 0.5567 | 0.3242 | 0.3655 | 497.2 / 469.2 / 778.2 |

Granite improves every complete-evidence cutoff and every ranking metric on both v2 and v3: v2 five/short/long +82/+55/+34 hits (five +5.36 pp), ranking R@1 +0.0497, MRR +0.0594; v3 five/short/long +65/+58/+34 hits (five +4.25 pp), ranking R@1 +0.0435, MRR +0.0540.

### LoCoMo v2 — complete-evidence by category

| Category | Q | e5 five/short/long | granite five/short/long | Δ five/short/long |
| --- | --- | --- | --- | --- |
| 1 | 279 | 4/15/37 | 10/21/41 | +6/+6/+4 |
| 2 | 320 | 121/173/218 | 151/197/230 | +30/+24/+12 |
| 3 | 92 | 8/11/20 | 10/15/22 | +2/+4/+2 |
| 4 | 840 | 324/463/602 | 368/484/618 | +44/+21/+16 |

### LoCoMo v2 — ranking by category

| Category | Model | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | multilingual-e5-small | 0.0179 | 0.0490 | 0.1350 | 0.1075 | 0.0888 |
| 1 | granite-embedding-97m-multilingual-r2 | 0.0288 | 0.0808 | 0.1907 | 0.1640 | 0.1337 |
| 2 | multilingual-e5-small | 0.1578 | 0.3245 | 0.5511 | 0.2890 | 0.3421 |
| 2 | granite-embedding-97m-multilingual-r2 | 0.2827 | 0.4499 | 0.6140 | 0.4073 | 0.4452 |
| 3 | multilingual-e5-small | 0.0815 | 0.1033 | 0.1582 | 0.1256 | 0.1218 |
| 3 | granite-embedding-97m-multilingual-r2 | 0.0562 | 0.1087 | 0.2187 | 0.1413 | 0.1412 |
| 4 | multilingual-e5-small | 0.1696 | 0.3244 | 0.5016 | 0.2781 | 0.3262 |
| 4 | granite-embedding-97m-multilingual-r2 | 0.2119 | 0.3629 | 0.5557 | 0.3209 | 0.3725 |

### LoCoMo v3 — complete-evidence by category

| Category | Q | e5 five/short/long | granite five/short/long | Δ five/short/long |
| --- | --- | --- | --- | --- |
| 1 | 279 | 3/14/52 | 7/19/59 | +4/+5/+7 |
| 2 | 320 | 132/175/242 | 153/195/246 | +21/+20/+4 |
| 3 | 92 | 12/18/26 | 10/18/27 | -2/+0/+1 |
| 4 | 840 | 420/560/701 | 462/593/723 | +42/+33/+22 |

### LoCoMo v3 — ranking by category

| Category | Model | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | multilingual-e5-small | 0.0178 | 0.0777 | 0.2027 | 0.1588 | 0.1302 |
| 1 | granite-embedding-97m-multilingual-r2 | 0.0363 | 0.1099 | 0.2307 | 0.2079 | 0.1641 |
| 2 | multilingual-e5-small | 0.1563 | 0.3079 | 0.5402 | 0.2874 | 0.3411 |
| 2 | granite-embedding-97m-multilingual-r2 | 0.2726 | 0.4050 | 0.6145 | 0.3947 | 0.4382 |
| 3 | multilingual-e5-small | 0.0707 | 0.1313 | 0.2427 | 0.1564 | 0.1627 |
| 3 | granite-embedding-97m-multilingual-r2 | 0.0743 | 0.1605 | 0.2517 | 0.1775 | 0.1741 |
| 4 | multilingual-e5-small | 0.1726 | 0.4114 | 0.6334 | 0.3135 | 0.3866 |
| 4 | granite-embedding-97m-multilingual-r2 | 0.2011 | 0.4697 | 0.6774 | 0.3524 | 0.4262 |

## Resources and latency

| Run | Runtime (s) | Ingest (s / turns/s) | Peak RSS (MiB) | Search mean / p50 / p95 (ms) | Wall time `/usr/bin/time` | Whole-process max RSS (MiB) |
| --- | --- | --- | --- | --- | --- | --- |
| evals v1.1 e5 | 139.11 | n/a | n/a (report) | C: 94.561 / 124.172 (p50 / p95) | 2:19.26 | 2079.30 |
| evals v1.1 granite | 744.69 | n/a | n/a (report) | C: 442.466 / 566.899 (p50 / p95) | 12:24.79 | 1193.78 |
| LoCoMo v2 multilingual-e5-small | 1361.41 | 1155.43 / 5.09 | 2134.87 | 121.9 / 108.7 / 228.6 | 22:41.44 | n/a (per-conversation mcp VmHWM reported) |
| LoCoMo v2 granite-embedding-97m-multilingual-r2 | 6393.57 | 5658.95 / 1.04 | 736.98 | 467.1 / 449.5 / 691.8 | 1:46:33 | n/a (per-conversation mcp VmHWM reported) |
| LoCoMo v3 multilingual-e5-small | 1506.98 | 1265.78 / 4.65 | 2137.42 | 144.2 / 129.7 / 251.4 | 25:06.99 | n/a (per-conversation mcp VmHWM reported) |
| LoCoMo v3 granite-embedding-97m-multilingual-r2 | 6510.12 | 5728.92 / 1.03 | 738.11 | 497.2 / 469.2 / 778.2 | 1:48:30 | n/a (per-conversation mcp VmHWM reported) |

Measurement method: LoCoMo `peak_rss_mib` is the maximum `VmHWM` sampled from `/proc/<pid>/status` across the spawned `openlore mcp` processes just before shutdown (max across 10 conversations); `ingest_seconds`/`ingest_turns_per_second` cover only `memory_remember` ingestion (5,882 turns total); search latency is `memory_search` wall time. Eval runs report whole-process max RSS from `/usr/bin/time -v` (`Maximum resident set size` in KiB, converted to MiB) because `openlore-evals` runs in-process, and no mcp subprocess RSS is available. Granite uses ~2.9x less RSS (737–738 MiB vs 2,135–2,137 MiB), ~4.8x smaller ONNX (93.70 vs 448.48 MiB) and ~3.9x smaller cache dir, but is ~4.3–4.7x slower end-to-end (ingest ~4.5x slower; search p50 ~3.6–4.1x higher; evals runtime 5.35x higher with C latency p50 4.68x higher).

## Caveats and anomalies

- **No failures or OOMs.** All runs exited 0. The granite evals run exceeded the 10-minute foreground wrapper timeout and continued in the background to normal completion (12:24.79 wall), recorded without retry.
- **Absolute timings are host/load dependent.** e5 controls matched committed quality exactly, but latency on this host was faster than historical committed reports (e.g. v2 p50 108.7 ms vs 177.1 ms reported historically). Compare models within this report, not across hosts.
- **Quantized vs fp32 comparison.** Granite ran its registry-first `model_quint8_avx2.onnx` (quantized, 93.7 MiB); e5 ran fp32 `model.onnx` (448.5 MiB). This is the registry-configured behavior, not an equal-precision bakeoff; a fp32 granite run or a quantized e5 run could shift both speed and quality.
- **Why granite is slower** despite a smaller graph is not diagnosed here (probable quantized ONNX/CLS-pooling path differences); the measured ~4.3–5.4x slowdown is consistent across evals, ingest and query latency.
- `metadata.model` artifact fields and `metadata.resources` are new additive fields; historical reports were not modified. All new reports are committed alongside this comparison.
- Dataset, tokenizer, model weights and caches stay outside the repository; only reports and documentation are committed.

## Recommendation

**Keep `intfloat/multilingual-e5-small` as the default model in v0.1.0.** Granite-embedding-97m-multilingual-r2 is a clear quality win for LoCoMo-style long-conversation retrieval (complete-evidence hits and ranking metrics improve on both v2 and v3; five-result hits +5.36 pp on v2 and +4.25 pp on v3), and it cuts model disk and process RSS substantially. However, it is ~4.3–5.4x slower (ingest and search latency) and regresses on the Spanish v1.1 eval (Recall@1 0.689 vs 0.750, MRR 0.789 vs 0.833, nDCG@10 0.829 vs 0.859; cross-lingual MRR 0.683 vs 0.702), so promoting it to default would trade latency and Spanish eval quality for LoCoMo gains.

**Recommendation:** ship the `--model`/`-model` selection path (already added) and document granite as an opt-in for LoCoMo/long-conversation retrieval workloads where memory/disk matter more than runtime. Before considering a default switch, investigate the ~4.5x granite slowdown (quantized graph vs pooling path) and re-evaluate with equal precision on the Spanish and cross-lingual evals; Harrier remains unmeasured here due to missing ONNX artifacts.
