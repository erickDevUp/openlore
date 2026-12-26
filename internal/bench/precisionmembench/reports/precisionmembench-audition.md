# OpenLore PrecisionMemBench audition

> **Caveat:** Vendor-made benchmark with small N (35 seed beliefs; 77 single-turn cases + 12 session turn assertions); our numbers are a retrieval-only OpenLore adaptation, not the official vendor protocol or leaderboard; English-only; no LLM judge; US$0 retrieval-only.

- Generated (UTC): `2026-12-26T15:36:59Z`
- Engine commit: `6938452ce512b7da373e779d9ca4478cc4540f82`
- Broken-build commit (scratch copy of same engine): `eee41a5cb20f104d468afb0a001f6cb9f6fc360a`
- Dataset: `PrecisionMemBench` (github.com/tenurehq/precisionMemBench, commit `61a712a1754e7d27b6dee42da32a2c214b003ece`, license MIT)
- Fixture `beliefs.seed.json`: sha256 `35659b3b9a581b644fc6746e1b4e902c3e7b56c0973b546bf7b0816a69e3de98`, 33303 bytes
- Fixture `retrieval.cases.json`: sha256 `09e99f0852280538abe34b03570f65583fdb10df3c554b7150f0f665d5db709c`, 35940 bytes
- Fixture `session-retrieval.cases.json`: sha256 `f24a359cdb2bf50237e1ab463af938cd54a81917f64c8d97304de318aed4cc1c`, 37967 bytes
- Counts: beliefs=35, single-turn cases=77, sessions=2, session turns=12

## Systems

| System | Mode | OpenLore version | Binary sha256 | Model | Max repeat runtime s | Peak RSS MiB | DB disk MiB max | Ingest beliefs/s | Queries |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| main-hybrid | hybrid | openlore dev | `71dc6b152b41b72b1b9f771c2c95998b6d8c2fc507eb1e7635d003b47aa67f83` | ibm-granite/granite-embedding-97m-multilingual-r2 | 38.47 | 1414.93 | 0.39 | 2.17 | 89 |
| lexical-only | lexical-only | openlore dev | `71dc6b152b41b72b1b9f771c2c95998b6d8c2fc507eb1e7635d003b47aa67f83` | none (lexical-only; no embedding model loaded) | 0.45 | 28.82 | 0.31 | 458.53 | 89 |
| broken-scope-off | hybrid | openlore dev | `00b16b99d7ed96894bf0809a8cee27ab21b1bef481e8ed696b77f2e9eb9302bb` | ibm-granite/granite-embedding-97m-multilingual-r2 | 32.75 | 1415.54 | 0.39 | 2.57 | 89 |

## Primary metrics by system (mean across repeats, repeat range)

| System | Metric | Mean | Min | Max | Range |
| --- | --- | --- | --- | --- | --- |
| main-hybrid | mean_precision | 0.0675 | 0.0675 | 0.0675 | 0.0000 |
| main-hybrid | mean_recall | 1.0000 | 1.0000 | 1.0000 | 0.0000 |
| main-hybrid | pass_rate | 0.1124 | 0.1124 | 0.1124 | 0.0000 |
| main-hybrid | must_exclude_accuracy | 0.4286 | 0.4286 | 0.4286 | 0.0000 |
| main-hybrid | scope_accuracy | 1.0000 | 1.0000 | 1.0000 | 0.0000 |
| main-hybrid | supersession_chain_accuracy | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| main-hybrid | cross_user_isolation_accuracy | 1.0000 | 1.0000 | 1.0000 | 0.0000 |
| lexical-only | mean_precision | 0.2122 | 0.2122 | 0.2122 | 0.0000 |
| lexical-only | mean_recall | 0.9630 | 0.9630 | 0.9630 | 0.0000 |
| lexical-only | pass_rate | 0.2022 | 0.2022 | 0.2022 | 0.0000 |
| lexical-only | must_exclude_accuracy | 0.5357 | 0.5357 | 0.5357 | 0.0000 |
| lexical-only | scope_accuracy | 1.0000 | 1.0000 | 1.0000 | 0.0000 |
| lexical-only | supersession_chain_accuracy | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| lexical-only | cross_user_isolation_accuracy | 1.0000 | 1.0000 | 1.0000 | 0.0000 |
| broken-scope-off | mean_precision | 0.0580 | 0.0580 | 0.0580 | 0.0000 |
| broken-scope-off | mean_recall | 1.0000 | 1.0000 | 1.0000 | 0.0000 |
| broken-scope-off | pass_rate | 0.0787 | 0.0787 | 0.0787 | 0.0000 |
| broken-scope-off | must_exclude_accuracy | 0.3571 | 0.3571 | 0.3571 | 0.0000 |
| broken-scope-off | scope_accuracy | 0.0787 | 0.0787 | 0.0787 | 0.0000 |
| broken-scope-off | supersession_chain_accuracy | 0.0000 | 0.0000 | 0.0000 | 0.0000 |
| broken-scope-off | cross_user_isolation_accuracy | 0.0000 | 0.0000 | 0.0000 | 0.0000 |

## Published vendor baseline reproduction

- Status: `not-reproducible`
- Attempted: vendor vector baseline (nomic-embed-text 768 seed embeddings + Ollama query embedding + MongoDB Atlas Local $vectorSearch)
- Note: Not reproducible in this offline US$0 retrieval-only protocol: ollama not installed and nomic/mxbai models absent; MongoDB Atlas Local image not present (docker images empty); vendor provider baselines need external LLM/provider stacks. No different embedder or stack was substituted; verdict capped at gate-only per protocol. See docs/design/evals/auditions/precisionmembench.md.
- Vendor published baselines:
  - `tenure` (test-results/baseline/retrieval-report-tenure.json): 77/77 passed; mean precision 1.0; mean recall 1.0; p50 9.25 ms
  - `open-knowledge-format` (test-results/baseline/retrieval-report-open-knowledge-format.json): 36/77 passed; mean precision 0.4685; mean recall 0.9147
  - `vector (mxbai)` (test-results/baseline/retrieval-report-vector.json): 11/77 passed; mean precision 0.0876; mean recall 1.0; p50 71.87 ms
  - `vector (nomic)` (test-results/baseline/nomic-retrieval-report-vector.json): 11/77 passed; mean precision 0.0876; mean recall 1.0; p50 34.18 ms
  - `mem0` (test-results/baseline/retrieval-report-mem0.json): 9/77 passed; mean precision 0.0552; mean recall 0.9884

## Pre-registered rule evaluation and verdict

- Noise floor (max repeat range over primary metrics/systems): `0.0000`
- Main beats lexical above noise floor on 1/7 primary metrics: `false`
- Broken build mustExclude violations: `18`; scope violation items: `567`; max drop vs main: `1.0000` (`cross_user_isolation_accuracy`); broken gate passed: `true`
- Published baseline reproduced: `false`; max repeat runtime: `38.47 s` (<120s: `true`); cost: US$0
- **Verdict: `discard`**

Justification: main beats lexical on 1/7 primary metrics above noise floor 0.0000 (need >=2); broken scope-off mustExcludeViolations=18 scopeViolationItems=567 maxDrop=1.0000 (cross_user_isolation_accuracy) gate=true; published baseline reproduced=false; max repeat runtime 38.47 s (<120s=true); cost US$0; verdict=discard.

### Main vs lexical deltas

| Metric | Main | Lexical | Delta | Beats noise floor |
| --- | --- | --- | --- | --- |
| mean_precision | 0.0675 | 0.2122 | -0.1447 | false |
| mean_recall | 1.0000 | 0.9630 | +0.0370 | true |
| pass_rate | 0.1124 | 0.2022 | -0.0899 | false |
| must_exclude_accuracy | 0.4286 | 0.5357 | -0.1071 | false |
| scope_accuracy | 1.0000 | 1.0000 | +0.0000 | false |
| supersession_chain_accuracy | 0.0000 | 0.0000 | +0.0000 | false |
| cross_user_isolation_accuracy | 1.0000 | 1.0000 | +0.0000 | false |

Detailed per-case reports for each system are written alongside this summary in the same output directory.
