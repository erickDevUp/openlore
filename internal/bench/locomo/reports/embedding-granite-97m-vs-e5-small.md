# Embedding model comparison: granite-embedding-97m-multilingual-r2 vs multilingual-e5-small

- Generated (UTC): `2026-12-24`; updated `2026-12-25` with the v2/v3 decision framing, the throughput-inversion investigation, and the equal-precision follow-up (106-B2: e5 qint8 + granite fp32); updated `2026-12-25` with the final owner decision (default = granite fp32).
- Default model at measurement time: `intfloat/multilingual-e5-small`; **final owner decision (2026-12-25): default = granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`** (see final conclusion section).
- Candidate: `ibm-granite/granite-embedding-97m-multilingual-r2`
- Companion structured data: [`embedding-granite-97m-vs-e5-small.json`](embedding-granite-97m-vs-e5-small.json)
- Scope: retrieval-only Spanish v1.1 evals (systems A/B/C), LoCoMo v2 (complete-evidence rules), LoCoMo v3 (same rules/presentation as the v3 scratch build from `b4213d1`), and the equal-precision follow-up LoCoMo v2 runs for e5 qint8 and granite fp32. All real runs were sequential on one host; new follow-up runs used new report files and historical reports were not modified.
- Decision metric: **LoCoMo v2 and v3** (long-conversation retrieval). Spanish v1.1 evals are reported only as regression/invariants, not as a quality verdict.

## Artifacts and configuration

| Model | Repository | Revision | ONNX file | Precision | ONNX SHA-256 | ONNX bytes (MiB) | Cache dir bytes at run (MiB) | Dims | Pooling / prefixes |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| e5-small | `intfloat/multilingual-e5-small` | not pinned in descriptor | `onnx/model.onnx` | fp32 | `ca456c06b3a9505ddfd9131408916dd79290368331e7d76bb621f1cba6bc8665` | 470,268,510 (448.48) | 487,352,505 (464.78) | 384 | mean; `query: ` / `passage: ` |
| e5-small-qint8 | `intfloat/multilingual-e5-small` | not pinned in descriptor | `onnx/model_qint8_avx512_vnni.onnx` | qint8 | `dd476dd0c2514e9b9be83aeb3853fac0763e0bdf4a71645407587d77c48a2d88` | 118,346,824 (112.86) | 605,699,329 (577.64)* | 384 | mean; `query: ` / `passage: ` |
| granite-97m-r2-qint8 | `ibm-granite/granite-embedding-97m-multilingual-r2` | `d0638e6c9b1f30388df3fd3187951b547c422883` | `onnx/model_quint8_avx2.onnx` | qint8 | `a6022dd8220ea6f6595562a1328ee216f4a94faa55362f2f4747c80f1e78772e` | 98,247,878 (93.70) | 123,564,810 (117.84) | 384 | cls; no prefixes |
| granite-97m-r2-fp32 | `ibm-granite/granite-embedding-97m-multilingual-r2` | `d0638e6c9b1f30388df3fd3187951b547c422883` | `onnx/model.onnx` | fp32 | `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70` | 390,004,608 (371.94) | 513,569,418 (489.78)* | 384 | cls; no prefixes |

The original registry-order comparison was precision-asymmetric: granite ran its first available candidate (`model_quint8_avx2.onnx`, quantized) while e5-small ran fp32 `model.onnx`. The 106-B2 follow-up adds the missing equal-precision runs in the same harness (e5 qint8 and granite fp32), so the artifact matrix below separates model quality from precision effects. The quantized files are int8 weight quantization of similarly sized models (~97M vs ~118M parameters, both 12 layers at hidden size 384), not smaller architectures. \*`model_disk_bytes` is the whole model cache directory at run time and includes sibling candidates downloaded into the same directory; use `onnx_bytes` for the exact artifact size. Model cache: `/tmp/opencode/openlore-models` (never in the repository). Dataset `locomo10.json` sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`; Qwen3-0.6B tokenizer sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`.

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
- Equal-precision follow-up commits on branch: `260385e` feat(bench): allow forcing a registered ONNX candidate per run (bench `--model-file` → `OPENLORE_MODEL_FILE` → `HugotConfig.ModelFile`, report `precision` field); `6c1796e` fix(mcp): keep stdout exclusive to JSON-RPC protocol (needed for granite fp32 fallback notice). Follow-up binaries: e5 qint8 run used `openlore` sha256 `9add04302cc9b399e452b61b2fc01675175fa8ce0e6cd3e5b4c950833933550e` and `openlore-bench` sha256 `9e59ee87a729aee3b7285c1d06f142202b12d7015701c1ed87c4e5ac10d26901` (built before the stdout-isolation fix; e5 qint8 does not trigger the hugot fallback notice); granite fp32 run used `openlore` sha256 `c85f134bb9b138d053a0746a4bea6ddb22923110994c37e4d7354f537bc7e1ff` and `openlore-bench` sha256 `8528e3ac0b28e8d9fcccaca8e186a4acfb356be97befeabe989ec7091674ced5` (built at `6c1796e`).
- Equal-precision downloads (both completed, size and SHA-256 verified before runs): e5 `onnx/model_qint8_avx512_vnni.onnx` = 118,346,824 B, sha256 `dd476dd0c2514e9b9be83aeb3853fac0763e0bdf4a71645407587d77c48a2d88` (~5m13s, ~0.37 MB/s); granite `onnx/model.onnx` = 390,004,608 B, sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70` (~9m21s, ~0.68 MB/s).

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

# Equal-precision follow-up (LoCoMo v2 only, same harness, new report files)
openlore-bench locomo-v2 --openlore <openlore> --dataset /tmp/opencode/locomo-inspect/locomo10.json \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --model intfloat/multilingual-e5-small --model-file onnx/model_qint8_avx512_vnni.onnx \
  --out-json internal/bench/locomo/reports/locomo-retrieval-v2-embedding-e5-small-qint8.json \
  --out-md internal/bench/locomo/reports/locomo-retrieval-v2-embedding-e5-small-qint8.md
openlore-bench locomo-v2 --openlore <openlore> --dataset /tmp/opencode/locomo-inspect/locomo10.json \
  --tokenizer /tmp/opencode/qwen3-tokenizer/tokenizer.json \
  --model ibm-granite/granite-embedding-97m-multilingual-r2 --model-file onnx/model.onnx \
  --out-json internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.json \
  --out-md internal/bench/locomo/reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.md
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

## Equal-precision follow-up — LoCoMo v2 artifact matrix (106-B2)

Four artifact/precision combinations now run on the same LoCoMo v2 harness (same dataset, tokenizer, environment, sequential host; new report files):

### Quality and artifact matrix

| Run | Report | ONNX file (precision, bytes) | five | short | long | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| e5-small fp32 (existing) | `locomo-retrieval-v2-embedding-e5-small.{json,md}` | `onnx/model.onnx` (fp32, 470,268,510 B / 448.48 MiB) | 457 (29.85%) | 662 (43.24%) | 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |
| e5-small qint8 (new) | `locomo-retrieval-v2-embedding-e5-small-qint8.{json,md}` | `onnx/model_qint8_avx512_vnni.onnx` (qint8, 118,346,824 B / 112.86 MiB) | 474 (30.96%) | 672 (43.89%) | 882 (57.61%) | 0.1458 | 0.2783 | 0.4283 | 0.2527 | 0.2846 |
| granite-97m-r2 qint8 (existing) | `locomo-retrieval-v2-embedding-granite-97m-r2.{json,md}` | `onnx/model_quint8_avx2.onnx` (qint8, 98,247,878 B / 93.70 MiB) | 539 (35.21%) | 717 (46.83%) | 911 (59.50%) | 0.1837 | 0.3140 | 0.4807 | 0.2994 | 0.3300 |
| granite-97m-r2 fp32 (new) | `locomo-retrieval-v2-embedding-granite-97m-r2-fp32.{json,md}` | `onnx/model.onnx` (fp32, 390,004,608 B / 371.94 MiB) | 538 (35.14%) | 723 (47.22%) | 907 (59.24%) | 0.1857 | 0.3204 | 0.4840 | 0.3000 | 0.3324 |

Full artifact SHA-256 values are in the artifacts table above and in each report's `metadata.model`.

### Resource matrix

| Run | Peak RSS (MiB) | Search mean / p50 / p95 (ms) | Ingest (s / turns/s) | Runtime (s) | Wall `/usr/bin/time` |
| --- | --- | --- | --- | --- | --- |
| e5-small fp32 (existing) | 2134.87 | 121.9 / 108.7 / 228.6 | 1155.43 / 5.09 | 1361.41 | 22:41.44 |
| e5-small qint8 (new) | 827.10 | 233.0 / 220.1 / 355.0 | 2577.25 / 2.28 | 2955.08 | 49:15.14 |
| granite-97m-r2 qint8 (existing) | 736.98 | 467.1 / 449.5 / 691.8 | 5658.95 / 1.04 | 6393.57 | 1:46:33 |
| granite-97m-r2 fp32 (new) | 1662.01 | 146.8 / 132.3 / 256.6 | 1635.22 / 3.60 | 1898.14 | 31:38.14 |

### Equal-precision findings

- **Quantization effect (e5 qint8 vs e5 fp32):** quality is preserved/slightly higher on these metrics (five +17 hits, short +10, long +5; R@1 +0.0118, MRR +0.0128; treat as near parity/quantization noise, not a claimed quality gain), while peak RSS drops 2.58x (2134.87 -> 827.10 MiB) and ONNX shrinks 3.97x (448.48 -> 112.86 MiB). But runtime is **2.17x slower** (1361 -> 2955 s), ingest 2.23x slower (5.09 -> 2.28 turns/s), and search p50 2.03x higher (108.7 -> 220.1 ms).
- **Quantization effect (granite qint8 vs granite fp32):** quality is near parity (five +1, short −6, long +4; R@1 −0.0019, MRR −0.0006), while peak RSS drops 2.25x (1662.01 -> 736.98 MiB) and ONNX shrinks 3.97x (371.94 -> 93.70 MiB). Runtime is **3.37x slower** with qint8 (1898 -> 6394 s), ingest 3.46x slower (3.60 -> 1.04 turns/s), and search p50 3.40x higher (132.3 -> 449.5 ms).
- **Equal precision at fp32 (granite fp32 vs e5 fp32):** granite wins quality on every metric (five +81 hits / +5.29 pp, short +61, long +30; R@1 +0.0516, MRR +0.0601) with 1.28x lower peak RSS (1662 vs 2135 MiB) and 1.21x smaller ONNX (371.94 vs 448.48 MiB), while being only **1.39x slower overall** (1898 vs 1361 s), 1.42x slower ingest (3.60 vs 5.09 turns/s), and 1.22x higher search p50 (132.3 vs 108.7 ms).
- **Equal precision at qint8 (granite qint8 vs e5 qint8):** granite wins quality on every metric (five +65 hits / +4.25 pp, short +45, long +29; R@1 +0.0379, MRR +0.0467) with 1.12x lower peak RSS (737 vs 827 MiB) and 1.20x smaller ONNX (93.70 vs 112.86 MiB), while being **2.16x slower overall** (6394 vs 2955 s), 2.20x slower ingest (1.04 vs 2.28 turns/s), and 2.04x higher search p50 (449.5 vs 220.1 ms).
- **Conclusion:** the earlier "2.9x less RSS and 4.3–5.4x slower" headline mixed precision (e5 fp32 vs granite qint8). At equal fp32 the quality/RSS/disk gains of granite cost only ~1.2–1.4x latency; at equal qint8 the latency cost is ~2x and the RSS/disk edge narrows to ~1.1–1.2x. Quantization in the pure-Go GoMLX simplego backend is a latency-for-memory trade for both models (~2–3.4x slower for ~2.3–2.6x less RSS and ~4x smaller ONNX, with negligible quality change), not a speed optimization.
- **Granite fp32 execution path:** hugot v0.9.1 first tries GoMLX dynamic axes on `onnx/model.onnx`, which fails to build ModernBERT's broadcast shape (`axis #1 is dynamic for one operand, and the other is not 1 for BinaryOp (Add)`), then automatically falls back to concrete input shapes (`DynamicAxesEnabled=false`, `PaddingEnabled=true`) and prints a notice. That notice goes to `os.Stdout` in hugot; the first granite fp32 attempt failed at the first `memory_remember` because the notice corrupted MCP JSON-RPC stdout (`invalid character 'G'`). Commit `6c1796e` keeps `openlore mcp` stdout exclusive to JSON-RPC (redirecting the global `os.Stdout` to stderr), after which the recorded granite fp32 run succeeded; its metrics are on the concrete-shape/padding path. The other three artifacts run on the dynamic-axes path.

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

Measurement method: LoCoMo `peak_rss_mib` is the maximum `VmHWM` sampled from `/proc/<pid>/status` across the spawned `openlore mcp` processes just before shutdown (max across 10 conversations); `ingest_seconds`/`ingest_turns_per_second` cover only `memory_remember` ingestion (5,882 turns total); search latency is `memory_search` wall time. Eval runs report whole-process max RSS from `/usr/bin/time -v` (`Maximum resident set size` in KiB, converted to MiB) because `openlore-evals` runs in-process, and no mcp subprocess RSS is available. In this original registry-order comparison, granite used ~2.9x less RSS (737–738 MiB vs 2,135–2,137 MiB), ~4.8x smaller ONNX (93.70 vs 448.48 MiB) and ~3.9x smaller cache dir, but was ~4.3–4.7x slower end-to-end; the equal-precision follow-up above shows that gap mixes model and precision (at equal fp32 granite costs ~1.39x runtime, at equal qint8 ~2.16x).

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

### Equal-precision resolution of the hypothesis

Ruled out by measurement: tokenizer cost, CLS/mean pooling implementation, padding/batching, dynamic-axes/caching configuration, model load time, first-call compilation, and input length differences (matched-token comparisons still show ~6–7x for the original fp32-vs-qint8 pair).

The 106-B2 equal-precision follow-up resolves the precision/architecture confound:

- **e5 qint8 is also slower than e5 fp32** (runtime 2.17x, search p50 2.03x, ingest 2.23x) despite cutting RSS 2.58x and ONNX 3.97x, with quality near parity. Quantized execution itself is slow on GoMLX simplego, not just granite's ModernBERT graph.
- **granite fp32 is 3.37x faster than granite qint8** (search p50 3.40x lower, ingest 3.46x faster) at near-identical quality, while qint8 saves 2.25x RSS and 3.97x ONNX.
- **At equal precision**, granite vs e5 is only 1.39x slower overall (fp32) or 2.16x slower overall (qint8), with 1.28x/1.12x lower RSS and 1.21x/1.20x smaller ONNX and clearly better LoCoMo quality. The original ~6–7x per-token gap and ~4.3–5.4x end-to-end gap were dominated by comparing e5's fp32 path against granite's quantized path.

Remaining mechanism (consistent with graph op evidence, not per-op profiled): quantized graphs (`DynamicQuantizeLinear`/`MatMulInteger`/`Cast`/`LayerNormalization` and, for granite, ModernBERT attention/RoPE ops) execute much slower than the heavily-used fp32 BERT `MatMul` path in GoMLX simplego; onnx-gomlx's `QuantizedDense` fusion does not appear to offset this here. Granite fp32 additionally hits a GoMLX dynamic-axes broadcast compilation failure on first call and runs on hugot's concrete-shape fallback (`PaddingEnabled=true`), which is the measured fp32 path.

Next measurements: (1) per-op profiling in GoMLX to quantify `DynamicQuantizeLinear`/`Cast`/`LayerNormalization`/RoPE shares and why e5 qint8 is ~2.2x slower than fp32; (2) verify onnx-gomlx fusion coverage and simplego int8 kernel behavior; (3) if pure-Go speed matters, evaluate fixing the dynamic-axes broadcast shape in the ModernBERT fp32 graph or backend; (4) only if accepted, evaluate a non-default backend against the repo's `CGO_ENABLED=0` constraint.

### Adoption implications

- Smaller quantized footprint does **not** translate to faster inference in this pure-Go stack: both e5 and granite qint8 trade ~2.3–2.6x lower RSS and ~4x smaller ONNX for ~2–3.4x slower runtime with negligible quality change. The original 4.3–5.4x granite slowdown was precision-mixed; at equal fp32 granite is only ~1.2–1.4x slower than e5, and at equal qint8 ~2x slower.
- For interactive agent memory (frequent `memory_search` in MCP), e5 fp32 remains the lowest-latency default; granite fp32 is a much more attractive quality opt-in than granite qint8 if ~1.4x latency is acceptable. On RAM-constrained hosts, e5 qint8 cuts peak RSS from ~2.13 GiB to ~827 MiB without changing model or quality, at ~2.2x latency cost; owner decides whether that trade is worth it (default untouched).
- Keep e5 as the default and granite as opt-in; if promoting granite later, prefer the fp32 artifact (currently second candidate, order unchanged here) rather than the registry-first qint8 artifact, and re-check RSS/latency on the concrete-shape fp32 path.

## Caveats and anomalies

- **No failures/OOMs in recorded runs.** All recorded runs exited 0 and produced reports. One pre-recorded granite fp32 attempt failed at the first `memory_remember` because hugot's GoMLX fallback notice was printed to stdout and corrupted MCP JSON-RPC (`invalid character 'G'`); fixed in `6c1796e` (MCP stdout isolation) and the successful granite fp32 run was then recorded. The granite evals run in the original batch exceeded the 10-minute foreground wrapper timeout and continued in the background to normal completion (12:24.79 wall), recorded without retry.
- **Absolute timings are host/load dependent.** e5 controls matched committed quality exactly, but latency on this host was faster than historical committed reports (e.g. v2 p50 108.7 ms vs 177.1 ms reported historically). Compare models within this report, not across hosts.
- **Equal-precision follow-up scope.** LoCoMo v2 was rerun for e5 qint8 and granite fp32; v1.1 evals and LoCoMo v3 were not rerun at those artifacts (the v2/v3 verdict and v1.1 invariants from the original artifacts still hold). Reported `model_disk_bytes` is the full cache directory at run time and includes sibling candidates; use `onnx_bytes` for exact artifact size.
- **Granite fp32 GoMLX path.** hugot v0.9.1's dynamic-axes execution fails to compile ModernBERT's broadcast operation (`axis #1 is dynamic for one operand, and the other is not 1 for BinaryOp (Add)`), falls back to concrete shapes with padding enabled, and logs the fallback to stdout; commit `6c1796e` isolates MCP stdout so clients receive clean JSON-RPC. Granite fp32 measurements reflect that concrete-shape fallback path. The e5 qint8 report was produced with the pre-`6c1796e` binary; e5 qint8 does not trigger the fallback notice, so the only difference is log routing.
- **v1.1 eval composition.** 50/70 cases are seeded synthetic fixtures, 66/70 are ranking cases (1 case = 1.5 pp R@1), most categories have 5–8 cases, and FTS5-only B already reaches R@1 0.659; v1.1 is kept for invariants only.
- `metadata.model` gains an additive `precision` field; historical reports were not modified. All new reports are committed alongside this comparison.
- Dataset, tokenizer, model weights and caches stay outside the repository; only reports and documentation are committed; temporary probes were removed from the worktree.

## Prior recommendation (before owner decision)

**Keep `intfloat/multilingual-e5-small` as the default model in v0.1.0 (code default unchanged).** On the decision metrics (LoCoMo v2 and v3), granite-embedding-97m-multilingual-r2 is the clear quality winner: every complete-evidence cutoff and ranking metric improves on both original benchmarks, and the equal-precision LoCoMo v2 follow-up confirms the quality gain persists at both fp32 (five +81 hits / +5.29 pp, R@1 0.1857 vs 0.1340, MRR 0.3000 vs 0.2399) and qint8 (five +65 hits / +4.25 pp, R@1 0.1837 vs 0.1458, MRR 0.2994 vs 0.2527). However, the earlier "2.9x less RSS and 4.3–5.4x slower" framed e5 fp32 against granite qint8. At equal precision:
- **fp32:** granite is only ~1.39x slower (search p50 1.22x), uses 1.28x less RSS (1662 vs 2135 MiB) and 1.21x smaller ONNX (372 vs 448 MiB), with clearly better quality.
- **qint8:** granite is ~2.16x slower (search p50 2.04x), uses only 1.12x less RSS (737 vs 827 MiB) and 1.20x smaller ONNX, with clearly better quality.
- **Quantization trade:** e5 qint8 keeps quality near parity while cutting RSS 2.58x (2135 -> 827 MiB), but is ~2.17x slower; granite qint8 cuts RSS 2.25x and ONNX 3.97x vs granite fp32 but is ~3.37x slower. In this pure-Go GoMLX stack, quantization buys memory/disk at a latency cost for both models.
The v1.1 Spanish eval remains a non-decisive regression/invariant check (`leaks=0`, isolation parity, exact e5 control; no failures recorded).

**Recommendation:** keep `intfloat/multilingual-e5-small` fp32 as the low-latency default; document granite as opt-in via `--model`, and if promoting granite later prefer the fp32 artifact (quality/disk/RSS trade is much better than qint8's latency) rather than the current registry-first `model_quint8_avx2.onnx` candidate (candidate order unchanged here). For RAM-bound deployments, e5 qint8 drops peak RSS from ~2.13 GiB to ~827 MiB with the same model and near-parity quality at ~2.2x latency; that is an owner decision and the code default is untouched. Next: per-op profiling of the quantized GoMLX simplego path and the ModernBERT dynamic-axes broadcast compile failure; Harrier remains unmeasured due to missing ONNX artifacts.

## Final conclusion — owner decision (2026-12-25)

**Default = granite fp32** (`ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`, dim 384, candidate order fp32 first then `onnx/model_quint8_avx2.onnx`). This supersedes the prior recommendation above: the owner decided on 2026-12-25 that granite fp32 becomes the default model (106-B4). Prior 106-B3 (e5 qint8 default) and item 107 (e5 qint8 performance/static graph) are cancelled.

- **Four-corner LoCoMo v2 matrix (recorded above):**

  | Corner | ONNX file (precision) | five / short / long | R@1 | R@3 | R@10 | MRR | nDCG@10 | Peak RSS (MiB) | Search p50 (ms) |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | e5 fp32 | `onnx/model.onnx` (fp32) | 457 / 662 / 877 | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 | 2134.87 | 108.7 |
  | e5 qint8 | `onnx/model_qint8_avx512_vnni.onnx` (qint8) | 474 / 672 / 882 | 0.1458 | 0.2783 | 0.4283 | 0.2527 | 0.2846 | 827.10 | 220.1 |
  | granite fp32 | `onnx/model.onnx` (fp32) | 538 / 723 / 907 | 0.1857 | 0.3204 | 0.4840 | 0.3000 | 0.3324 | 1662.01 | 132.3 |
  | granite qint8 | `onnx/model_quint8_avx2.onnx` (qint8) | 539 / 717 / 911 | 0.1837 | 0.3140 | 0.4807 | 0.2994 | 0.3300 | 736.98 | 449.5 |

- **Rationale:** at equal fp32 precision granite fp32 beats e5 fp32 in quality on every metric with **1.28x less peak RSS** (1662.01 vs 2134.87 MiB) and **1.22x higher search p50** (132.3 vs 108.7 ms); measured granite fp32 used the concrete-shape fallback path described below.
- **Alternatives remain selectable via `--model`/`--model-file`** (or `OPENLORE_MODEL_FILE`): e5 fp32 (`intfloat/multilingual-e5-small`, `onnx/model.onnx`, `--model intfloat/multilingual-e5-small`), e5 qint8 (`onnx/model_qint8_avx512_vnni.onnx`, `--model intfloat/multilingual-e5-small --model-file onnx/model_qint8_avx512_vnni.onnx`), and granite qint8 (`onnx/model_quint8_avx2.onnx`, `--model-file onnx/model_quint8_avx2.onnx`).
- **Existing banks:** the bank guard matches model id and dim, so existing e5 banks (`intfloat/multilingual-e5-small`, dim 384) still load unchanged; however their stored vectors are in e5 vector space while new queries embed in granite vector space, so retrieval quality degrades. When switching an existing bank's default from e5 to granite, re-embed with `openlore bank set-embedding --db <path> --bank <name>` (uses the new granite default) or opt out with `--clear`. No automatic migration is added and user databases are not rewritten.
- **Hugot fallback note:** under hugot v0.9.1, granite fp32 fails the ModernBERT dynamic-axes compile (`axis #1 is dynamic for one operand, and the other is not 1 for BinaryOp (Add)`) and falls back to concrete shape with padding enabled, printing a warning to stdout. The measured granite fp32 LoCoMo v2 run used this fallback path. Commit `6c1796e` isolates `openlore mcp` stdout to JSON-RPC so the warning no longer corrupts protocol output and stays its own separate commit.
