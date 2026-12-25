# Embedding model comparison: granite-embedding-97m-multilingual-r2 vs multilingual-e5-small

- Generated (UTC): `2026-12-24`; updated `2026-12-25` with the v2/v3 decision framing and the throughput-inversion investigation.
- Default model (unchanged): `intfloat/multilingual-e5-small`
- Candidate: `ibm-granite/granite-embedding-97m-multilingual-r2`
- Companion structured data: [`embedding-granite-97m-vs-e5-small.json`](embedding-granite-97m-vs-e5-small.json)
- Scope: retrieval-only Spanish v1.1 evals (systems A/B/C), LoCoMo v2 (complete-evidence rules), and LoCoMo v3 (same rules/presentation as the v3 scratch build from `b4213d1`). All real runs were sequential on one host.
- Decision metric: **LoCoMo v2 and v3** (long-conversation retrieval). Spanish v1.1 evals are reported only as regression/invariants, not as a quality verdict.

## Artifacts and configuration

| Model | Repository | Revision | ONNX file | ONNX SHA-256 | ONNX bytes (MiB) | Cache dir bytes (MiB) | Dims | Pooling / prefixes |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| e5-small | `intfloat/multilingual-e5-small` | not pinned in descriptor | `onnx/model.onnx` | `ca456c06b3a9505ddfd9131408916dd79290368331e7d76bb621f1cba6bc8665` | 470,268,510 (448.48) | 487,352,505 (464.78) | 384 | mean; `query: ` / `passage: ` |
| granite-97m-r2 | `ibm-granite/granite-embedding-97m-multilingual-r2` | `d0638e6c9b1f30388df3fd3187951b547c422883` | `onnx/model_quint8_avx2.onnx` | `a6022dd8220ea6f6595562a1328ee216f4a94faa55362f2f4747c80f1e78772e` | 98,247,878 (93.70) | 123,564,810 (117.84) | 384 | cls; no prefixes |

Granite ran with the first available registry ONNX candidate (`model_quint8_avx2.onnx`, quantized), while e5-small ran its fp32 `model.onnx`: this compares the models as configured by the registry, not at equal numeric precision. The 4.8x smaller granite file is int8 weight quantization of a similarly sized model (~97M vs ~118M parameters, both 12 layers at hidden size 384), not a smaller architecture. Model cache: `/tmp/opencode/openlore-models` (never in the repository). Dataset `locomo10.json` sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`; Qwen3-0.6B tokenizer sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`.

**Harrier candidate:** skipped. No ONNX artifacts were available in this environment, and `torch`/`optimum` were not installed; no conversion was attempted.

## Decision framework: v2/v3 decide, v1.1 evals are regression/invariants

The model decision rests on LoCoMo v2 and v3 complete-evidence and ranking metrics, which exercise real long-conversation retrieval (5,882 turns per run, 1,531/1,536 questions). The Spanish v1.1 eval suite is kept as a regression/invariant check only (`leaks=0`, bank/tenant isolation, e5 control reproduces baseline exactly, no harness errors), not as evidence that one embedding model is better:

- **Synthetic-dominated cases.** 50 of 70 v1.1 cases are hand-authored seeded fixtures (`origin: own`, toy projects such as Aurora/Borealis); only 20 of 70 come from `beauty` (KB) cases.
- **Small ranking denominator.** 66 of 70 cases are ranking cases (4 out-of-corpus). One flipped ranking case changes overall R@1 by 1/66 = 1.5 pp. Most categories contain only 5–8 cases (`aislamiento` 5, `continuidad` 6, `decisiones` 7, `detalles_exactos` 8, `hechos_directos` 8, `procedencia` 5, `temporal_contradiccion` 6; only `kb` has 25), so one case inside a category moves R@1 by 12.5–20 pp.
- **Lexically dominated.** System B (FTS5-only, no embeddings) already reaches R@1 0.659 on the same 70 cases, close to system C hybrid scores (e5 0.750, granite 0.689). The 0.750 vs 0.689 gap is about 4 ranking cases out of 66, and B alone explains most of the absolute score.
- **Regression signal still valid.** Both runs preserve `leaks=0`, identical isolation behavior, and exact e5 control reproduction; the numeric v1.1 table below is retained for inspection, with any large category swing treated as small-sample noise rather than a model verdict.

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

## Quality — LoCoMo v2 and v3 (decision metric; 1,531 complete-evidence questions, ranking on 1,536)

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

## Regression/invariants — Spanish v1.1 evals (system C hybrid; non-decisive)

These results confirm behavior and invariants only (see decision framework above). B lexical control is identical across both runs (overall R@1/R@3/R@10/MRR/nDCG = 0.659/0.758/0.803/0.716/0.737); A is empty.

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

| Category | Cases | e5 R@1 | granite R@1 | e5 MRR | granite MRR | e5 nDCG@10 | granite nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| aislamiento | 5 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 | 1.0000 |
| continuidad | 6 | 0.8333 | 0.8333 | 0.8667 | 0.8611 | 0.8978 | 0.8927 |
| decisiones | 7 | 0.8571 | 0.7143 | 0.9286 | 0.8571 | 0.9473 | 0.8946 |
| detalles_exactos | 8 | 0.8750 | 0.8750 | 0.9375 | 0.9375 | 0.9539 | 0.9539 |
| hechos_directos | 8 | 0.7500 | 0.7500 | 0.8542 | 0.8438 | 0.8914 | 0.8827 |
| kb | 25 | 0.6905 | 0.5476 | 0.7825 | 0.6815 | 0.8119 | 0.7444 |
| procedencia | 5 | 0.4000 | 0.4000 | 0.5000 | 0.5000 | 0.5262 | 0.5262 |
| temporal_contradiccion | 6 | 0.6667 | 0.6667 | 0.8333 | 0.8056 | 0.8770 | 0.8552 |

For transparency: on v1.1 system C, granite is lower overall (R@1 −6.1 pp, MRR −0.044, nDCG@10 −0.031; only R@10 slightly higher, 0.955 vs 0.939) with the largest drop in `kb` (R@1 0.548 vs 0.690 on 25 cases). Under the decision framework this is not a verdict metric (synthetic-heavy, small per-category n, lexically dominated by B), but it is recorded as a visible regression/invariant signal alongside `leaks=0`, isolation parity, and exact e5 control match.

## Resources and latency

| Run | Runtime (s) | Ingest (s / turns/s) | Peak RSS (MiB) | Search mean / p50 / p95 (ms) | Wall time `/usr/bin/time` | Whole-process max RSS (MiB) |
| --- | --- | --- | --- | --- | --- | --- |
| evals v1.1 e5 | 139.11 | n/a | n/a (report) | C: 94.561 / 124.172 (p50 / p95) | 2:19.26 | 2079.30 |
| evals v1.1 granite | 744.69 | n/a | n/a (report) | C: 442.466 / 566.899 (p50 / p95) | 12:24.79 | 1193.78 |
| LoCoMo v2 multilingual-e5-small | 1361.41 | 1155.43 / 5.09 | 2134.87 | 121.9 / 108.7 / 228.6 | 22:41.44 | n/a (per-conversation mcp VmHWM reported) |
| LoCoMo v2 granite-embedding-97m-multilingual-r2 | 6393.57 | 5658.95 / 1.04 | 736.98 | 467.1 / 449.5 / 691.8 | 1:46:33 | n/a (per-conversation mcp VmHWM reported) |
| LoCoMo v3 multilingual-e5-small | 1506.98 | 1265.78 / 4.65 | 2137.42 | 144.2 / 129.7 / 251.4 | 25:06.99 | n/a (per-conversation mcp VmHWM reported) |
| LoCoMo v3 granite-embedding-97m-multilingual-r2 | 6510.12 | 5728.92 / 1.03 | 738.11 | 497.2 / 469.2 / 778.2 | 1:48:30 | n/a (per-conversation mcp VmHWM reported) |

Measurement method: LoCoMo `peak_rss_mib` is the maximum `VmHWM` sampled from `/proc/<pid>/status` across the spawned `openlore mcp` processes just before shutdown (max across 10 conversations); `ingest_seconds`/`ingest_turns_per_second` cover only `memory_remember` ingestion (5,882 turns total); search latency is `memory_search` wall time. Eval runs report whole-process max RSS from `/usr/bin/time -v` (`Maximum resident set size` in KiB, converted to MiB) because `openlore-evals` runs in-process, and no mcp subprocess RSS is available. Granite uses ~2.9x less RSS (737–738 MiB vs 2,135–2,137 MiB), ~4.8x smaller ONNX (93.70 vs 448.48 MiB) and ~3.9x smaller cache dir, but is ~4.3–4.7x slower end-to-end (ingest ~4.5–4.9x slower; search p50 ~3.6–4.1x higher; evals runtime 5.35x higher with C latency p50 4.68x higher).

## Throughput inversion: why is granite slower despite being smaller?

End-to-end, granite ingests at ~1.03–1.04 turns/s vs e5's 4.65–5.09 turns/s and answers `memory_search` at p50 ~450–469 ms vs ~109–130 ms. A direct microbenchmark isolates the cause to **inference execution, not tokenization, pooling, padding, batching, caching, or model loading**.

### Microbenchmark setup and results

A temporary pure-Go probe (`CGO_ENABLED=0 GOMAXPROCS=2`, Go 1.27.5, hugot v0.9.1, onnx-gomlx v0.5.45, gomlx/compute v0.1.41) loaded each cached model with `hugot.NewGoSession` + `FeatureExtractionConfig`, then measured tokenizer-only time (`EncodeWithAnnotations`), warm single-text `RunRaw` (CLS/mean-free raw output) and `RunPipeline` (pooled), and an 8-item batch. Text samples were the same query and a 14-word English sentence repeated x1/x4/x12 plus `hello ` x32/x128; probes ran sequentially on the same host immediately before this report update.

| Input text (tokens e5/granite) | e5 raw / pipeline ms | e5 tok/s (raw / pipe) | granite raw / pipeline ms | granite tok/s (raw / pipe) | time ratio (pipeline, same text) |
| --- | --- | --- | --- | --- | --- |
| query (12 / 11) | 67.4 / 58.4 | 178 / 206 | 398.0 / 372.9 | 27.6 / 29.5 | 6.4x |
| 14-word sentence (24 / 22) | 111.9 / 108.1 | 214 / 222 | 686.0 / 711.0 | 32.1 / 30.9 | 6.6x |
| sentence x4 (91 / 83) | 373.3 / 383.6 | 244 / 237 | 2646.2 / 2571.9 | 31.4 / 32.3 | 6.7x |
| sentence x12 (267 / 243) | 1369.2 / 1414.9 | 195 / 189 | 7713.2 / 8027.6 | 31.5 / 30.3 | 5.7x |
| `hello ` x32 (67 / 35) | 338.5 / 332.2 | 198 / 202 | 1176.1 / 1205.0 | 29.8 / 29.0 | 3.6x (per token 6.9x) |
| `hello ` x128 (259 / 131) | 1563.0 / 1452.9 | 166 / 178 | 4468.4 / 4561.3 | 29.3 / 28.7 | 3.1x (per token 6.2x) |
| batch of 8 same sentence (ms/item) | 114.2 | — | 727.9 | — | 6.4x |

Additional probe measurements:

- **Inference throughput:** e5 ~166–244 tokens/s vs granite ~27–32 tokens/s, i.e. **~6–7x slower per token** at matched token counts, roughly constant per token (granite ~31–35 ms/token vs e5 ~4–6 ms/token). The slowdown grows linearly with token count, not with a fixed per-call overhead.
- **Tokenizer:** e5 0.020–0.206 ms/op vs granite 1.28–1.70 ms/op (~30–60x slower tokenizer). It is still <0.5% of a granite call (~1.3 ms of ~686 ms for 22 tokens) and negligible for both.
- **Model loading:** granite loads faster (1,028 ms vs 2,617 ms), consistent with its smaller file; loading is a one-time cost per process and not the cause.
- **First call vs warm:** after a 0.54–1.13 s first-call compile, steady-state per-call times remain ~5.7–6.7x apart (granite 11 tokens=373 ms warm), so graph compilation/initialization is not the recurring cause.
- **Pooling path:** `RunRaw` vs `RunPipeline` differ by ≤5% for both models (granite query 398 vs 373 ms; e5 query 67 vs 58 ms), ruling out CLS (`tokens[0]` copy) vs mean pooling and the `poolTokens` Go loop.
- **Batching/padding:** both pipelines report `GoMLX DynamicAxesEnabled=true PaddingEnabled=false MaxCache=-1`, no bucket cache configured, and identical single output `last_hidden_state[-1 -1 384]:float32`. Batch of 8 shows the same 6.4x per-item gap, ruling out batch padding or batching strategy.

### ONNX graph evidence

An ONNX `ModelProto` op histogram of the exact cached files:

| Graph | Nodes | Initializers | Key ops |
| --- | --- | --- | --- |
| e5-small `model.onnx` (fp32) | 1,243 | 198 (197 fp32) | 96 `MatMul`, 12 `Softmax`, 12 `Erf`, 0 quantize/dequantize/MatMulInteger ops |
| granite `model_quint8_avx2.onnx` (int8) | 1,903 | 172 (98 int8 + 74 fp32) | 74 `MatMulInteger`, 99 `DynamicQuantizeLinear`, 164 `Cast`, 25 `LayerNormalization`, 12 `Softmax`, 12 `Sigmoid`, `Sin`/`Cos`/`Range`/`Split`/`Squeeze` (RoPE + ModernBERT attention), 1 `DequantizeLinear` |

Model configs: e5-small is BERT-style (12 layers, hidden 384, 512 max positions), granite is `ModernBertModel` (12 layers, hidden 384, intermediate 1,536, 12 heads, `local_attention=128`, `global_attn_every_n_layers=3`, `max_position_embeddings=32768`, `vocab_size=180000`). Granite's graph does dynamic per-call activation quantization (`DynamicQuantizeLinear`) into `MatMulInteger`, plus explicit `Cast`/`LayerNormalization`/RoPE ops on every call; e5's graph is plain fp32 `MatMul`. Both run on the pure-Go GoMLX simplego backend with `CGO_ENABLED=0`.

### Ruled out vs remaining hypotheses

Ruled out by measurement: tokenizer cost, CLS/mean pooling implementation, padding/batching, dynamic-axes/caching configuration, model load time, first-call compilation, and input length differences (matched-token comparisons still show ~6–7x).

Remaining hypothesis (supported by graph + timing, not yet isolated): granite's ~6–7x slower per-token inference comes from executing its **quantized ModernBERT graph on GoMLX's pure-Go simplego backend** — per-call `DynamicQuantizeLinear`/`MatMulInteger`/`Cast`/`LayerNormalization` and ModernBERT attention/RoPE ops are far more expensive than e5's heavily-used fp32 BERT `MatMul` path, and onnx-gomlx's `DynamicQuantizeLinear`+`MatMulInteger` fusion detector (QuantizedDense) does not appear to produce a speedup here. This is a runtime/backend interaction, not a property of "smaller quantized model = faster". Whether the gap is driven mainly by quantization ops or by the ModernBERT architecture has **not** been isolated because an fp32 granite run was not completed:

- fp32 granite `onnx/model.onnx` (390,004,608 B) was requested from the same pinned HF revision twice; this host's download throughput was ~0.14–0.87 MB/s and both attempts timed out after reaching only ~52–59 MB (partial file removed; not in the repo). RAM was ~1.5–2.3 GiB available (7.7 GiB total, ~6.8 GiB swap free), so an fp32 load is tight but likely feasible on a host with a faster link.
- Next measurements: (1) run the same speedprobe with fp32 granite `onnx/model.onnx` to separate quantization overhead from ModernBERT architecture; (2) profile per-op time in GoMLX (or run a quantized e5 candidate) to quantify `DynamicQuantizeLinear`/`Cast`/`LayerNormalization`/RoPE shares; (3) verify onnx-gomlx fusion coverage and simplego int8 kernel behavior for this graph; (4) only if pure-Go speed cannot be recovered, evaluate whether a non-default backend is acceptable given the repo's `CGO_ENABLED=0` constraint.

### Adoption implications

- Smaller quantized footprint does **not** translate to faster inference in this pure-Go stack: granite trades ~2.9x lower RSS and ~4.8x smaller ONNX for ~4.3–5.4x slower end-to-end and ~6–7x slower per-token inference. That means slower conversation ingest, ~3.6–4.1x slower `memory_search` p50, and ~5.35x longer eval runs.
- For interactive agent memory (frequent `memory_search` in MCP), e5's latency is preferable unless the LoCoMo quality gain (~+4–5 pp five-hit recall, ~+0.04–0.05 ranking R@1/MRR) is worth the latency cost or the workload is offline/batch ingest on a RAM-constrained host.
- Keep e5 as the default; expose granite as opt-in and revisit the default only after the quantized/ModernBERT execution path is profiled/fixed or measured at equal precision. A fp32 granite fallback would remove the disk/RSS advantage (~390 MB ONNX), so the memory tradeoff needs re-measuring too.

## Caveats and anomalies

- **No failures or OOMs.** All runs exited 0. The granite evals run exceeded the 10-minute foreground wrapper timeout and continued in the background to normal completion (12:24.79 wall), recorded without retry.
- **Absolute timings are host/load dependent.** e5 controls matched committed quality exactly, but latency on this host was faster than historical committed reports (e.g. v2 p50 108.7 ms vs 177.1 ms reported historically). Compare models within this report, not across hosts.
- **Quantized vs fp32 comparison.** Granite ran its registry-first `model_quint8_avx2.onnx` (quantized, 93.7 MiB); e5 ran fp32 `model.onnx` (448.5 MiB). This is the registry-configured behavior, not an equal-precision bakeoff; fp32 granite was not measurable here due to slow download (~390 MB at ~0.14–0.87 MB/s), so precision vs architecture attribution remains a labelled hypothesis.
- **v1.1 eval composition.** 50/70 cases are seeded synthetic fixtures, 66/70 are ranking cases (1 case = 1.5 pp R@1), most categories have 5–8 cases, and FTS5-only B already reaches R@1 0.659; v1.1 is kept for invariants only.
- `metadata.model` artifact fields and `metadata.resources` are new additive fields; historical reports were not modified. All new reports are committed alongside this comparison.
- Dataset, tokenizer, model weights and caches stay outside the repository; only reports and documentation are committed; microbenchmark probes and partial fp32 download were temporary and removed from the worktree.

## Recommendation

**Keep `intfloat/multilingual-e5-small` as the default model in v0.1.0.** On the decision metric (LoCoMo v2 and v3), granite-embedding-97m-multilingual-r2 is the clear quality winner: every complete-evidence cutoff and ranking metric improves on both benchmarks (five-result hits +5.36 pp on v2 and +4.25 pp on v3; v2 ranking R@1 0.184 vs 0.134 and MRR 0.299 vs 0.240; v3 R@1 0.178 vs 0.135 and MRR 0.324 vs 0.270). It also cuts ONNX/cache disk ~3.8–4.8x and process RSS ~2.9x. However, it is ~4.3–5.4x slower end-to-end (~6–7x slower per-token inference in the microbenchmark, driven by the quantized ModernBERT graph on the pure-Go GoMLX simplego backend), which materially hurts interactive search latency and ingest throughput. The v1.1 Spanish eval is a regression/invariant check only (synthetic-dominated, small n, lexically dominated); it shows no invariant failures (`leaks=0`, isolation parity, exact e5 control match) and its numeric dip is recorded but not decisive.

**Recommendation:** ship the `--model`/`-model` selection path and document granite as an opt-in for LoCoMo/long-conversation retrieval workloads where quality, RAM, and disk matter more than runtime. Before considering a default switch, isolate the quantized-ModernBERT slowdown (fp32 granite microbenchmark on a host with fast network, per-op profile of `DynamicQuantizeLinear`/`MatMulInteger`/`LayerNormalization`/RoPE, verify onnx-gomlx fusion/simplego kernels) and re-evaluate equal-precision quality/speed; Harrier remains unmeasured here due to missing ONNX artifacts.
