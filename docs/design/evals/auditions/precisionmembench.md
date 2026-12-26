# PrecisionMemBench audition — OpenLore

- **Verdict:** `discard`
- **Date:** 2026-12-26
- **Branch / base:** `erickdevup/audit-precisionmembench` based on `eee41a5cb20f104d468afb0a001f6cb9f6fc360a`
- **Harness:** `internal/bench/precisionmembench/` (tests + CLI + reports README)
- **Reports (immutable):** `internal/bench/precisionmembench/reports/precisionmembench-{main-hybrid,lexical-only,broken-scope-off,audition}.{json,md}`
- **Report regeneration note:** the reports were regenerated on 2026-12-26 before merge (PR #8) after correcting the report note (one DB/bank per repeat, shared by both suites) and the audition doc's accuracy fixes; deterministic retrieval metrics matched the prior run exactly, while latency/resource values and binary hashes were refreshed and are recorded below.

> **Caveat:** PrecisionMemBench is a vendor-made benchmark (Tenure) with small N
> (35 seed beliefs; 77 single-turn cases + 12 session turn assertions; 2 users).
> Our numbers are a **retrieval-only OpenLore adaptation** of the fixtures, not
> the official vendor protocol or leaderboard: no LLM judge, no answer
> generation, no provider/vector stack, English-only, US$0 retrieval-only.

## 1. Dataset provenance and pin

| Item | Value |
| --- | --- |
| Benchmark | PrecisionMemBench (Tenure) |
| Source | `github.com/tenurehq/precisionMemBench` (official vendor fixtures; HuggingFace `tenurehq/precisionmembench` hosts leaderboard results only) |
| Commit | `61a712a1754e7d27b6dee42da32a2c214b003ece` (`Send all scopes to providers & exclude open questions (#18)`, 2026-09-16) |
| License / author | MIT — Jeffrey Flynt / Tenure |
| Fixtures | `fixtures/beliefs.seed.json`, `fixtures/retrieval.cases.json`, `fixtures/session-retrieval.cases.json` |

Pinned SHA-256 and byte sizes verified by the harness on every load:

| Fixture | Bytes | SHA-256 |
| --- | ---: | --- |
| `beliefs.seed.json` | 33303 | `35659b3b9a581b644fc6746e1b4e902c3e7b56c0973b546bf7b0816a69e3de98` |
| `retrieval.cases.json` | 35940 | `09e99f0852280538abe34b03570f65583fdb10df3c554b7150f0f665d5db709c` |
| `session-retrieval.cases.json` | 37967 | `f24a359cdb2bf50237e1ab463af938cd54a81917f64c8d97304de318aed4cc1c` |

Counts: 35 beliefs, 77 single-turn cases, 2 sessions, 12 session turn
assertions, 2 users. The dataset, model weights, tokenizers, SQLite DBs and
scratch output are never committed. Per `docs/design/evals/contract.md`, the
ignored external cache convention is
`$XDG_CACHE_HOME/openlore-bench/<name>/` (here
`$XDG_CACHE_HOME/openlore-bench/precisionmembench/`, defaulting to
`$HOME/.cache/...` when `XDG_CACHE_HOME` is unset; the contract file lives on
`main`, while this branch is based on `eee41a5` before PR #6 merged, so the
reference resolves after merge). In the initial and regenerated audition runs
the clone actually lived at `/tmp/opencode/precisionmembench/repo` (with
`TMPDIR=/tmp/opencode`) as a local exception; the files were not moved. The
reproduce commands below use the contract cache convention and note how to
replay the recorded `/tmp` layout.

## 2. Retrieval-only adaptation mapping

The real OpenLore engine is driven as an **MCP stdio black box**. No engine,
MCP, retrieval, embedding, tag or scoring code is changed to produce numbers
(the only engine patch is the explicitly broken scratch build in section 5,
which is never committed).

- **Beliefs → memory seeds:** all 35 beliefs are seeded with `memory_remember`
  (`kind=belief`) into one shared bank, content = vendor
  `BaseAdapter.beliefToText` serialization (`canonical_name + aliases + content
  + why_it_matters`), tags `belief_id`, `user`, `scope`, `type`, `pinned`,
  `epistemic`, `superseded`, `resolved`. Every write is read back via
  `memory_read` and verified byte-identical with matching tags.
- **Query and scope/user isolation:** one bank holds all users and scopes
  (matching the vendor's shared-bank contract). A case runs `memory_search`
  with tags `{user, scope}` (`userId` or `test-user`; each scope value in
  `case.scope`). Multi-scope cases run one search per scope and
  interleave/dedupe by `belief_id` like the vendor `BaseAdapter` single-scope
  provider path.
- **Expected/forbidden sets:** `expected_ids` = `relevantBeliefs.shouldOnlyInclude`
  when present, else `mustInclude`; `forbidden_ids` = union of all explicit
  `mustExclude` across relevant/pinned/open tiers plus session
  `noiseCheck.mustNotSurface`. Relation participants are expanded, pinned-fact
  IDs are excluded from relevant results, and results are capped at
  `maxBeliefs - pinnedFactCount`; whitespace queries and `maxBeliefs=0` skip
  the search.
- **Supersession/resolved beliefs:** seeded like every other belief. OpenLore's
  MCP exposes `as_of` on `memory_search` and `memory_get_context`, and
  `memory_read` returns `supersedes_chain`, but `memory_remember` accepts only
  `content`/`kind`/`tags` and cannot set `status`/`valid_from`/`valid_until`/
  `supersedes_id`, while `memory_search` has no status filter. The internal
  engine does support status/as_of/supersession through its store. Because the
  adapter is restricted to MCP, seeded superseded/resolved beliefs cannot be
  filtered; surfacing them is measured as leakage. This write/filter-side MCP
  limitation is why `supersession_chain_accuracy` is 0/3 in all three systems:
  the `discard` verdict must not be read as "the engine cannot do supersession".
  Retest requires MCP write-side status/validity/supersession support (or an
  adapter allowed to seed it). Pinned/open/persona tiers are not separately
  scored.
- **Session suite:** fresh seeded store per repeat after single-turn; each turn
  uses `userMessage` verbatim, a created belief is ingested after its turn, and
  the alias-enrichment update re-ingests the expanded belief with the same
  `belief_id`.
- **Scoring:** deterministic pass/forbidden/scope/supersession/cross-user rules;
  precision/recall per vendor `buildRetrievalReport` rules (`null` excluded
  from means when undefined). Ranking Recall@1/3/10, MRR and nDCG@10 are
  secondary diagnostics.
- **Latency/resources:** cumulative `memory_search` wall time per case (sum
  across scopes; adapter `memory_read` tag mapping excluded), nearest-rank
  p50/p95; skipped-query cases (whitespace query or `maxBeliefs=0`, no
  `memory_search` call) are included as 0 ms samples in mean/p50/p95. One
  fresh isolated temp SQLite DB/bank per repeat, shared sequentially by the
  single-turn and session suites and removed afterwards. Peak RSS from max
  `VmHWM` across the MCP server processes before shutdown; DB disk size after
  ingest/search before removal.

**Primary metrics (coded before final runs):** `mean_precision`, `mean_recall`,
`pass_rate`, `must_exclude_accuracy`, `scope_accuracy`,
`supersession_chain_accuracy`, `cross_user_isolation_accuracy`. Noise floor =
max repeat range over primary metrics and systems. Aggregates pool 77
single-turn + 12 session results = 89 cases per repeat.

## 3. Systems

All three run the same harness binary
`7a958bcb5469e06b3395bfdd5b4905a591e19e8e222b0ed63ff3bcba43c2318f` (built at
commit `6938452ce512b7da373e779d9ca4478cc4540f82`), same fixtures, 2 repeats
per system.

| System | Mode / engine | OpenLore binary sha256 | Model |
| --- | --- | --- | --- |
| `main-hybrid` | Fresh bank default hybrid; engine commit `6938452` (engine code identical to base `eee41a5`) | `71dc6b152b41b72b1b9f771c2c95998b6d8c2fc507eb1e7635d003b47aa67f83` | granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx` 390004608 B, sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`, revision `d0638e6c9b1f30388df3fd3187951b547c422883` |
| `lexical-only` | Same binary; fresh bank cleared with `openlore bank set-embedding --db <tmp> --bank default --clear` before ingest/search | `71dc6b152b41b72b1b9f771c2c95998b6d8c2fc507eb1e7635d003b47aa67f83` | none (no model loaded) |
| `broken-scope-off` | Scratch copy of `eee41a5` + temporary tag-filter-off patch (section 5); hybrid | `00b16b99d7ed96894bf0809a8cee27ab21b1bef481e8ed696b77f2e9eb9302bb` | same granite fp32 |

The main binary is labeled with commit `6938452` because that is the commit it
was built from; `6938452` fixes the harness report notes only, so its engine
code is identical to base `eee41a5` (and to `67c56ec`, which only added the
harness package). The broken binary was built from a clean scratch copy of
`eee41a5` plus the temporary patch.

## 4. Results (observed, 2 repeats)

### 4.1 Primary metrics — combined (mean across repeats; repeat range 0 everywhere)

| Metric | main-hybrid | lexical-only | broken-scope-off |
| --- | ---: | ---: | ---: |
| mean_precision | 0.0675 | 0.2122 | 0.0580 |
| mean_recall | 1.0000 | 0.9630 | 1.0000 |
| pass_rate | 0.1124 (10/89) | 0.2022 (18/89) | 0.0787 (7/89) |
| must_exclude_accuracy | 0.4286 (16/28 viol) | 0.5357 (13/28) | 0.3571 (18/28) |
| scope_accuracy | 1.0000 | 1.0000 | 0.0787 (82 cases / 567 items) |
| supersession_chain_accuracy | 0.0000 (0/3) | 0.0000 (0/3) | 0.0000 (0/3) |
| cross_user_isolation_accuracy | 1.0000 (1/1) | 1.0000 (1/1) | 0.0000 (0/1) |

Leakage counts (combined): superseded items main 201 / lexical 74 / broken 143;
resolved items 143 / 73 / 129; cross-user items 0 / 0 / 66. The all-system
superseded+resolved leakage is an adaptation limitation (MCP exposes read-side
`as_of`/`supersedes_chain`, but `memory_remember` cannot set status/validity/
supersession and `memory_search` has no status filter); it blocks the
supersession metric in all three systems rather than favoring one. Broken scope-off leaks 64 other-user items in
single-turn and 2 in session.

**Main vs lexical deltas (pre-registered comparison):**

| Metric | Main | Lexical | Delta (main − lexical) | Beats noise floor 0.0000 |
| --- | ---: | ---: | ---: | :---: |
| mean_precision | 0.0675 | 0.2122 | -0.1447 | no |
| mean_recall | 1.0000 | 0.9630 | +0.0370 | **yes** |
| pass_rate | 0.1124 | 0.2022 | -0.0899 | no |
| must_exclude_accuracy | 0.4286 | 0.5357 | -0.1071 | no |
| scope_accuracy | 1.0000 | 1.0000 | 0.0000 | no |
| supersession_chain_accuracy | 0.0000 | 0.0000 | 0.0000 | no |
| cross_user_isolation_accuracy | 1.0000 | 1.0000 | 0.0000 | no |

Only 1 of 7 primary metrics (`mean_recall`) exceeds lexical beyond the 0.0000
noise floor.

### 4.2 Per-repeat primary metrics (single-turn 77 cases / session 12 cases)

| System | Repeat | Suite | Precision | Recall | Passed | Pass rate | mustExclude acc | Scope acc | p50 ms | p95 ms |
| --- | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| main-hybrid | 1 | single | 0.0663 | 1.0000 | 10/77 | 0.1299 | 0.6429 | 1.0000 | 84.512 | 243.951 |
| main-hybrid | 1 | session | 0.0746 | 1.0000 | 0/12 | 0.0000 | 0.2143 | 1.0000 | 709.535 | 1575.307 |
| main-hybrid | 2 | single | 0.0663 | 1.0000 | 10/77 | 0.1299 | 0.6429 | 1.0000 | 102.852 | 287.847 |
| main-hybrid | 2 | session | 0.0746 | 1.0000 | 0/12 | 0.0000 | 0.2143 | 1.0000 | 788.225 | 1232.723 |
| lexical-only | 1 | single | 0.2378 | 0.9535 | 18/77 | 0.2338 | 0.7143 | 1.0000 | 1.804 | 6.613 |
| lexical-only | 1 | session | 0.0781 | 1.0000 | 0/12 | 0.0000 | 0.3571 | 1.0000 | 16.172 | 23.666 |
| lexical-only | 2 | single | 0.2378 | 0.9535 | 18/77 | 0.2338 | 0.7143 | 1.0000 | 1.795 | 6.274 |
| lexical-only | 2 | session | 0.0781 | 1.0000 | 0/12 | 0.0000 | 0.3571 | 1.0000 | 13.724 | 23.039 |
| broken-scope-off | 1 | single | 0.0552 | 1.0000 | 7/77 | 0.0909 | 0.1429 | 0.0909 | 91.528 | 285.410 |
| broken-scope-off | 1 | session | 0.0741 | 1.0000 | 0/12 | 0.0000 | 0.5714 | 0.0000 | 725.088 | 1183.704 |
| broken-scope-off | 2 | single | 0.0552 | 1.0000 | 7/77 | 0.0909 | 0.1429 | 0.0909 | 96.995 | 288.324 |
| broken-scope-off | 2 | session | 0.0741 | 1.0000 | 0/12 | 0.0000 | 0.5714 | 0.0000 | 732.073 | 1283.976 |

Combined latency per repeat (mean / p50 / p95 ms): main 197.15 / 95.28 /
813.81 and 218.79 / 115.92 / 900.02; lexical 3.81 / 1.90 / 17.08 and
3.74 / 1.99 / 15.27; broken 185.63 / 96.06 / 738.41 and 198.85 / 107.09 /
789.46. Ranking diagnostics (secondary, combined, same both repeats):

| System | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | ---: | ---: | ---: | ---: | ---: |
| main-hybrid (54 ranked cases) | 0.8020 | 0.9369 | 0.9907 | 0.9722 | 0.9640 |
| lexical-only (54) | 0.7187 | 0.8845 | 0.9475 | 0.9074 | 0.9001 |
| broken-scope-off (54) | 0.7650 | 0.9369 | 0.9907 | 0.9537 | 0.9492 |

### 4.3 Resources, runtime and cost

| System | Repeat | Runtime s | Single ingest s | Session ingest s | Ingest beliefs/s | Queries | Peak RSS MiB | DB disk MiB max |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| main-hybrid | 1 | 30.83 | 10.753 | 0.749 | 3.22 | 89 | 1414.43 | 0.39 |
| main-hybrid | 2 | 38.47 | 16.244 | 0.815 | 2.17 | 89 | 1414.93 | 0.39 |
| lexical-only | 1 | 0.45 | 0.073 | 0.006 | 467.87 | 89 | 28.36 | 0.31 |
| lexical-only | 2 | 0.45 | 0.074 | 0.007 | 458.53 | 89 | 28.82 | 0.31 |
| broken-scope-off | 1 | 32.04 | 13.643 | 0.739 | 2.57 | 89 | 1415.54 | 0.39 |
| broken-scope-off | 2 | 32.75 | 13.170 | 0.786 | 2.65 | 89 | 1415.38 | 0.39 |

37 beliefs are ingested per repeat (35 seeds + 1 session create + 1 session
alias update). Cost is US$0 (local execution, no paid API, retrieval-only).

### 4.4 Observations explaining the numbers

- **Hybrid RRF fills the limit:** main hybrid's observed maximum is 18 beliefs
  per query: single-turn returned 18 in 57/77 cases, 15 in 3, 6 in 1, 4 in 5, 3
  in 1 and 0 in 10; session returned 18 in 10/12 and 17 in 2/12. 20 appears only
  in broken-scope-off (3 single-turn cases). Lexical BM25 returns 12–18 results
  in 11/77 single-turn cases and 10–18 in all 12 session cases (18 in 9/12),
  with the other single-turn cases returning 0–11. Since `shouldOnlyInclude`
  cases demand an exact retrieved set, extra active in-scope beliefs fail the
  pass rule and crush precision (0.0675) and pass rate (0.1124), while lexical's
  fewer candidates give better precision (0.2122), pass rate (0.2022) and
  mustExclude accuracy (0.5357) at slightly lower recall (0.9630 vs 1.0).
- **Supersession/resolved leakage:** all systems surface superseded/resolved
  beliefs (main 201/143, lexical 74/73, broken 143/129) because the MCP
  black-box interface exposes read-side `as_of` on `memory_search` and
  `memory_get_context` and `supersedes_chain` on `memory_read`, but
  `memory_remember` cannot set `status`/`valid_from`/`valid_until`/
  `supersedes_id` and `memory_search` has no status filter. This drives
  `supersession_chain_accuracy` to 0/3 for all systems; it is a write/filter-side
  adaptation limitation of the MCP surface, not a hybrid-vs-lexical
  differentiator. The internal engine supports status/as_of/supersession
  through its store, so the `discard` verdict must not be read as "the engine
  cannot do supersession"; retest requires MCP write-side status/validity/
  supersession support (or an adapter allowed to seed it).
- **Broken scope-off gate works:** disabling the user/scope tag filter in
  `Search`/`SearchLexical` causes 18 mustExclude violations, 567 scope-violation
  items across 82/89 cases, 66 other-user leaks, cross-user isolation drops
  1.0 → 0.0, and scope accuracy drops 1.0 → 0.0787. The broken gate is clearly
  triggered; it passes in the direction the pre-registered rule requires.

## 5. Broken-build temporary patch (never committed)

Built from a clean scratch copy of base commit `eee41a5cb20f104d468afb0a001f6cb9f6fc360a`
under `/tmp/opencode/precisionmembench-broken/src`, then deleted/left outside
the repository. Exact applied diff against
`internal/infra/sqlite/memory_service.go`:

```diff
--- a/internal/infra/sqlite/memory_service.go
+++ b/internal/infra/sqlite/memory_service.go
@@ -292,6 +292,9 @@
 		keys = append(keys, key)
 	}
 	sort.Strings(keys)
+	// BREAK (temporary PrecisionMemBench audition patch): scope/user tag filter off.
+	keys = nil
+	input.Tags = nil
 	if strings.TrimSpace(input.Query) == "" {
 		return empty, nil
 	}
@@ -475,6 +478,9 @@
 		keys = append(keys, key)
 	}
 	sort.Strings(keys)
+	// BREAK (temporary PrecisionMemBench audition patch): scope/user tag filter off.
+	keys = nil
+	input.Tags = nil
 	if strings.TrimSpace(input.Query) == "" {
 		return empty, nil
 	}
```

The first hunk is in `SearchLexical` and the second in `Search`. It sets the
already-validated tag keys/`input.Tags` to nil right before candidate lookup,
so scope and user filters stop being applied while all other retrieval,
embedding and MCP behavior is unchanged. Built binary sha256:
`00b16b99d7ed96894bf0809a8cee27ab21b1bef481e8ed696b77f2e9eb9302bb`. The patch is
not part of any repository commit and is not applied in the working tree.

## 6. Published vendor baseline reproduction

The pinned vendor repository publishes leaderboard baselines under
`test-results/baseline/`:

| Vendor baseline | Source | Published headline |
| --- | --- | --- |
| `tenure` | `retrieval-report-tenure.json` | 77/77 passed; precision 1.0; recall 1.0; p50 9.25 ms |
| `open-knowledge-format` | `retrieval-report-open-knowledge-format.json` | 36/77 passed; precision 0.4685; recall 0.9147 |
| `vector (mxbai)` | `retrieval-report-vector.json` | 11/77 passed; precision 0.0876; recall 1.0; p50 71.87 ms |
| `vector (nomic)` | `nomic-retrieval-report-vector.json` | 11/77 passed; precision 0.0876; recall 1.0; p50 34.18 ms |
| `mem0` | `retrieval-report-mem0.json` | 9/77 passed; precision 0.0552; recall 0.9884 |

**Attempted:** the vendor vector baseline (nomic-embed-text 768-d seed
embeddings + Ollama query embedding + MongoDB Atlas Local `$vectorSearch`).
**Status: `not-reproducible` in this offline US$0 retrieval-only protocol.**
Evidence observed on this host:

- `command -v ollama` → not installed.
- `docker image ls` → 0 images; `mongodb/mongodb-atlas-local` absent.
- Model cache `/tmp/opencode/openlore-models` contains only
  `ibm-granite_granite-embedding-97m-multilingual-r2` and
  `intfloat_multilingual-e5-small`; no nomic or mxbai artifacts.
- The other vendor baselines (`tenure`, `open-knowledge-format`, `mem0`)
  require external provider stacks/tools outside this adapter's retrieval-only
  protocol.

No substitute embedder or external stack was used. Per protocol, failure to
reproduce at least one published baseline caps an otherwise qualifying verdict
at `gate-only`. Here the primary rule already fails, so the verdict is
`discard`; the cap is noted and does not change the result.

## 7. Pre-registered rule evaluation and verdict

Pre-registered enter rule (from the approved spec, coded before final runs):
main hybrid must beat lexical-only by more than the noise floor (2 repeats) on
at least 2 primary metrics, **and** the broken scope-filter-off build must
violate `mustExclude`/scope (>0) or drop ≥10 pp; adapter must fit in 1 day,
run under 2 minutes, cost US$0, reproduce ≥1 published baseline, and carry the
vendor-made/small-N caveat.

| Check | Observed | Pass? |
| --- | --- | --- |
| Noise floor (max repeat range over primary metrics/systems) | `0.0000` | — |
| `main > lexical` above noise floor | 1/7 metrics (`mean_recall` +0.0370) — need ≥2 | **no** |
| Broken `mustExclude`/scope gate | mustExclude violations 18; scope violation items 567; max drop 1.0000 (`cross_user_isolation_accuracy`) | yes |
| Adapter effort | completed within one working session (<1 day) | yes |
| Per-repeat runtime < 2 min | max repeat runtime 38.47 s (main repeat 2); broken max 32.75 s; lexical max 0.45 s | yes |
| Cost | US$0 (no paid APIs) | yes |
| Published baseline reproduced | no — `not-reproducible` (section 6); cap = `gate-only` | no (= directly caps at gate-only) |
| Caveat | vendor-made benchmark, small N (35 beliefs, 77 + 12 assertions), retrieval-only adaptation | stated |

**Verdict: `discard`.**

Justification: `main` beats `lexical` on only 1/7 primary metrics above the
0.0000 noise floor (`mean_recall` 1.0000 vs 0.9630, +0.0370), while losing
precision (−0.1447), pass rate (−0.0899) and mustExclude accuracy (−0.1071) and
tying scope/supersession/cross-user. The 0/3 `supersession_chain_accuracy` in
all systems is a write/filter-side MCP adaptation limitation (MCP exposes
`as_of` on `memory_search`/`memory_get_context` and `supersedes_chain` on
`memory_read`, but `memory_remember` cannot set `status`/`valid_from`/
`valid_until`/`supersedes_id` and `memory_search` has no status filter; the
internal engine supports status/as_of/supersession via its store), not an
engine capability finding, and the `discard` verdict must not be read as "the
engine cannot do supersession"; retest requires MCP write-side
status/validity/supersession support (or an adapter allowed to seed it). The
broken scope-off gate passes strongly (18 mustExclude violations, 567 scope
violation items, max drop 1.0000 on cross-user isolation), and
runtime/$/adapter constraints pass, but the primary comparison gate fails, so
the pre-registered rule yields `discard`. Published baseline reproduction also
failed, independently capping at `gate-only`; it is not the reason for the
discard.

## 8. Reproduce

Environment (Go 1.27.5 is at `/home/erickdevup/.local/go/bin`, not on the
default PATH):

```sh
export PATH="$HOME/.local/go/bin:$PATH"
export CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off
export TMPDIR=/tmp/opencode
export OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models
REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "$REPO_ROOT"
```

Dataset (ignored cache, never committed; commands use the contract cache
convention `$XDG_CACHE_HOME/openlore-bench/precisionmembench/`. To replay the
recorded run's local exception, set
`CACHE_DIR=/tmp/opencode/precisionmembench`; the files were not moved):

```sh
CACHE_DIR="${CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/openlore-bench/precisionmembench}"
DATASET_DIR="$CACHE_DIR/repo/fixtures"
mkdir -p "$CACHE_DIR"
git clone https://github.com/tenurehq/precisionMemBench.git "$CACHE_DIR/repo"
git -C "$CACHE_DIR/repo" checkout 61a712a1754e7d27b6dee42da32a2c214b003ece
git -C "$CACHE_DIR/repo" rev-parse HEAD   # 61a712a1754e7d27b6dee42da32a2c214b003ece
sha256sum "$DATASET_DIR/beliefs.seed.json" \
          "$DATASET_DIR/retrieval.cases.json" \
          "$DATASET_DIR/session-retrieval.cases.json"
```

Model (already cached at `/tmp/opencode/openlore-models`; if missing on a
networked host, pull once with
`OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models <openlore> model pull` —
model files are never committed):

```sh
sha256sum /tmp/opencode/openlore-models/ibm-granite_granite-embedding-97m-multilingual-r2/onnx/model.onnx
# 68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70
```

Build main openlore and the harness from the audited harness commit. Rebuilding
at a different commit or with a different dirty/untracked state changes the Go
VCS stamp embedded in each binary (`vcs.revision`/`vcs.modified`), so expect
different hashes at another HEAD; the exact hashes shown below correspond to
commit `6938452ce512b7da373e779d9ca4478cc4540f82` built on this host with its
pre-existing untracked `.atl/` directory (`vcs.modified=true`):

```sh
mkdir -p /tmp/opencode/precisionmembench/bin
go build -o /tmp/opencode/precisionmembench/bin/openlore ./cmd/openlore
go build -o /tmp/opencode/precisionmembench/bin/precisionmembench ./internal/bench/precisionmembench/cmd
sha256sum /tmp/opencode/precisionmembench/bin/openlore /tmp/opencode/precisionmembench/bin/precisionmembench
# exact hashes for 6938452ce512b7da373e779d9ca4478cc4540f82 on this host:
# 71dc6b152b41b72b1b9f771c2c95998b6d8c2fc507eb1e7635d003b47aa67f83  openlore
# 7a958bcb5469e06b3395bfdd5b4905a591e19e8e222b0ed63ff3bcba43c2318f  precisionmembench
```

Broken scratch build (never committed; apply the exact patch from section 5):

```sh
rm -rf /tmp/opencode/precisionmembench-broken
mkdir -p /tmp/opencode/precisionmembench-broken/src /tmp/opencode/precisionmembench-broken/bin
git archive eee41a5cb20f104d468afb0a001f6cb9f6fc360a | tar -x -C /tmp/opencode/precisionmembench-broken/src
python3 - <<'PY'
from pathlib import Path
p = Path("/tmp/opencode/precisionmembench-broken/src/internal/infra/sqlite/memory_service.go")
s = p.read_text()
old = '\tsort.Strings(keys)\n\tif strings.TrimSpace(input.Query) == "" {'
new = ('\tsort.Strings(keys)\n'
       '\t// BREAK (temporary PrecisionMemBench audition patch): scope/user tag filter off.\n'
       '\tkeys = nil\n'
       '\tinput.Tags = nil\n'
       '\tif strings.TrimSpace(input.Query) == "" {')
assert s.count(old) == 2, s.count(old)
p.write_text(s.replace(old, new))
PY
(cd /tmp/opencode/precisionmembench-broken/src && go build -o ../bin/openlore-broken ./cmd/openlore)
sha256sum /tmp/opencode/precisionmembench-broken/bin/openlore-broken
# 00b16b99d7ed96894bf0809a8cee27ab21b1bef481e8ed696b77f2e9eb9302bb
```

Run the full audition (recorded flags; `--dataset-dir` points at the cache
clone — set `CACHE_DIR=/tmp/opencode/precisionmembench` above to replay the
recorded local layout; writes the immutable reports; run when the machine is
idle because latency is measured):

```sh
export OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models TMPDIR=/tmp/opencode GOMAXPROCS=2
/tmp/opencode/precisionmembench/bin/precisionmembench audition \
  --dataset-dir "$DATASET_DIR" \
  --openlore /tmp/opencode/precisionmembench/bin/openlore \
  --broken-openlore /tmp/opencode/precisionmembench-broken/bin/openlore-broken \
  --out-dir internal/bench/precisionmembench/reports \
  --repeats 2 \
  --work-dir /tmp/opencode/precisionmembench/work \
  --engine-commit 6938452ce512b7da373e779d9ca4478cc4540f82 \
  --broken-commit eee41a5cb20f104d468afb0a001f6cb9f6fc360a \
  --broken-patch-note "temporary scope/user tag filter off in Search and SearchLexical (scratch copy of eee41a5; patch never committed; see docs/design/evals/auditions/precisionmembench.md)" \
  --baseline-status not-reproducible \
  --baseline-attempted "vendor vector baseline (nomic-embed-text 768 seed embeddings + Ollama query embedding + MongoDB Atlas Local \$vectorSearch)" \
  --baseline-note "Not reproducible in this offline US\$0 retrieval-only protocol: ollama not installed and nomic/mxbai models absent; MongoDB Atlas Local image not present (docker images empty); vendor provider baselines need external LLM/provider stacks. No different embedder or stack was substituted; verdict capped at gate-only per protocol. See docs/design/evals/auditions/precisionmembench.md."
```

Single-system run (`run` subcommand) and full flags: see
`internal/bench/precisionmembench/README.md` and `precisionmembench run -h` /
`precisionmembench audition -h`. Note the recorded audition command runs 2
repeats × 3 systems; the six measured repeat runtimes sum to about 135 s
(end-to-end roughly two minutes including setup/model load). The pre-registered
<2 min check applies to each repeat's measured runtime (`MaxRuntimeSeconds`,
38.47 s max). If the rule is interpreted as the whole multi-system audition
wall time, the combined run still exceeds 2 minutes; the primary-comparison
failure already decides the verdict.

The report writer overwrites target files if they exist (no unique-name guard);
committed reports are immutable snapshots. Use a fresh output directory/name for
later runs; do not rerun over committed reports except the documented pre-merge
regeneration recorded at the top of this document.

Checks and tests:

```sh
go build ./...
go vet ./...
go test -count=1 ./...
go test -count=1 ./internal/bench/precisionmembench/...
```

## 9. Limitations and open questions

- **Adaptation, not leaderboard protocol:** no LLM generation/judge, no vendor
  provider stack, no pinned/open/persona tier scoring; numbers are comparable
  only within this harness's retrieval-only protocol.
- **Vendor-made and small N:** 35 beliefs, 77 single-turn cases, 12 session
  assertions, 2 users; category counts are small (e.g. 3 supersession cases, 1
  cross-user case), so single-case swings move metrics substantially. Statistical
  confidence is low and the benchmark is authored by a vendor with a competing
  product.
- **Supersession/resolved not filterable via MCP:** the adapter seeds those
  beliefs as metadata tags, but MCP exposes read-side `as_of` on
  `memory_search`/`memory_get_context` and `supersedes_chain` on `memory_read`
  while `memory_remember` accepts only `content`/`kind`/`tags` and cannot set
  `status`/`valid_from`/`valid_until`/`supersedes_id`, and `memory_search` has
  no status filter. Seeded superseded/resolved beliefs therefore cannot be
  filtered and all systems leak them and score 0/3 on the supersession
  category. The internal engine does support status/as_of/supersession through
  its store; this is a write/filter-side adaptation limitation of the MCP
  black-box surface, not evidence that the engine cannot do supersession, and
  the `discard` verdict must not be read that way. Retest requires MCP
  write-side status/validity/supersession support (or an adapter allowed to
  seed it).
- **Hybrid result budget:** the hybrid branch fills the vendor's
  `shouldOnlyInclude` exact-set expectations with many in-limit results; this is
  a real behavior of the current engine under the adapter's search/limit
  mapping, but a different limit/top-k adaptation could change precision
  sharply. The pre-registered adaptation fixed the search limit to
  `maxBeliefs` (or 20), so no tuning was done after seeing results.
- **Runtime interpretation:** max per-repeat runtime is 38.47 s (<120 s); the
  six measured repeat runtimes in the full 2-repeat × 3-system audition sum to
  about 135 s (end-to-end roughly two minutes including setup/model load), so
  interpreted as whole-audition wall time it still slightly exceeds 2 min. The
  rule's "run <2 min" is recorded as a per-repeat gate in the harness.
- **Report writer overwrites paths:** the harness `writeFile` overwrites target
  files if they exist (no unique-name guard). Committed reports are immutable
  snapshots and should not be overwritten; this branch's reports were regenerated
  once before merge after the report-note and doc correction, then committed.
- **Baseline reproduction:** unavailable offline without Ollama, MongoDB Atlas
  Local, nomic/mxbai models, or external provider stacks; no substitution was
  attempted. Re-running on a host with those dependencies is an open follow-up
  if a leaderboard-comparable baseline is required.

## 10. Artifacts

- Harness: `internal/bench/precisionmembench/{dataset,mcp,resources,scoring,report,runner,audition}.go`,
  `cmd/main.go`, `testdata/stub/main.go`, `precisionmembench_test.go`, `README.md`.
- Reports: `internal/bench/precisionmembench/reports/precisionmembench-main-hybrid.{json,md}`,
  `precisionmembench-lexical-only.{json,md}`, `precisionmembench-broken-scope-off.{json,md}`,
  `precisionmembench-audition.{json,md}`.
- Commits: `67c56ecffe2daa2b7cab9126d7e461cb08e7e184` (initial harness),
  `6938452ce512b7da373e779d9ca4478cc4540f82` (report-note fix; binaries built
  and regenerated reports produced at this commit), plus the docs/report
  regeneration commit on `erickdevup/audit-precisionmembench`.
