# PrecisionMemBench retrieval-only audition harness

Deterministic, retrieval-only harness for the vendor **PrecisionMemBench**
benchmark (Tenure, MIT, commit `61a712a1754e7d27b6dee42da32a2c214b003ece`),
driving the real OpenLore engine as an **MCP stdio black box** and scoring its
retrieved belief set against the benchmark's expected/forbidden sets. It is
measurement tooling only: no engine, MCP, retrieval, embedding, tag or scoring
behavior is changed to produce the numbers.

> **Caveat:** Vendor-made benchmark with small N (35 seed beliefs; 77
> single-turn cases + 12 session turn assertions). Our numbers are a
> retrieval-only OpenLore adaptation, not the official vendor protocol or
> leaderboard. English-only; no LLM judge; US$0 retrieval-only.

See the audition verdict and full evidence:
[`docs/design/evals/auditions/precisionmembench.md`](../../../docs/design/evals/auditions/precisionmembench.md).

## Dataset pin (never committed)

| Item | Value |
| --- | --- |
| Source | `github.com/tenurehq/precisionMemBench` (official vendor repo; HuggingFace `tenurehq/precisionmembench` only hosts leaderboard results) |
| Commit | `61a712a1754e7d27b6dee42da32a2c214b003ece` |
| License | MIT (Jeffrey Flynt / Tenure) |
| Files | `fixtures/beliefs.seed.json`, `fixtures/retrieval.cases.json`, `fixtures/session-retrieval.cases.json` |
| SHA-256 | beliefs `35659b3b9a581b644fc6746e1b4e902c3e7b56c0973b546bf7b0816a69e3de98`; cases `09e99f0852280538abe34b03570f65583fdb10df3c554b7150f0f665d5db709c`; session cases `f24a359cdb2bf50237e1ab463af938cd54a81917f64c8d97304de318aed4cc1c` |

The harness reads the three files from `--dataset-dir` and verifies all three
SHA-256 hashes on load; mismatch fails loudly. The dataset, model weights, DBs
and scratch files are never committed. Per `docs/design/evals/contract.md` (the
contract file lives on `main`; this branch is based on `eee41a5` before PR #6
merged, so the reference resolves after merge), the ignored external cache
convention is
`$XDG_CACHE_HOME/openlore-bench/<name>/` (`$HOME/.cache/...` when
`XDG_CACHE_HOME` is unset). In the initial and regenerated audition runs the
clone actually lived at `/tmp/opencode/precisionmembench/repo` (with
`TMPDIR=/tmp/opencode`) as a local exception; the files were not moved. The
commands below use the contract cache convention; to replay the recorded `/tmp`
layout, set `CACHE_DIR=/tmp/opencode/precisionmembench`.

```sh
CACHE_DIR="${CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/openlore-bench/precisionmembench}"
DATASET_DIR="$CACHE_DIR/repo/fixtures"
mkdir -p "$CACHE_DIR"
git clone https://github.com/tenurehq/precisionMemBench.git "$CACHE_DIR/repo"
git -C "$CACHE_DIR/repo" checkout 61a712a1754e7d27b6dee42da32a2c214b003ece
sha256sum "$DATASET_DIR/beliefs.seed.json" \
          "$DATASET_DIR/retrieval.cases.json" \
          "$DATASET_DIR/session-retrieval.cases.json"
```

## Retrieval-only adaptation mapping

- **Beliefs → memory seeds**: all 35 beliefs are seeded via `memory_remember`
  with `kind=belief` and content equal to the vendor `BaseAdapter.beliefToText`
  serialization (`canonical_name + aliases + content + why_it_matters`), with
  tags `belief_id`, `user`, `scope`, `type`, `pinned`, `epistemic`,
  `superseded`, `resolved`. Every write is read back via `memory_read` and
  verified byte-identical with matching tags.
- **User / scope sets**: one bank holds all beliefs. The case's `userId` (or
  `test-user`) and each `scope` value are passed as `memory_search` tag filters
  (`{"user", "scope"}`). Multi-scope cases run one search per scope and
  interleave/dedupe by `belief_id` like the vendor BaseAdapter for providers
  without multi-scope support. Cross-user isolation is therefore tag-scoped
  within the shared bank, matching the shared-bank contract.
- **Expected / forbidden sets**: `expected_ids` = `relevantBeliefs.shouldOnlyInclude`
  when present, else `mustInclude`; `forbidden_ids` = union of all explicit
  `mustExclude` IDs across `relevantBeliefs`, `pinnedFacts`, `openQuestions`
  (plus `noiseCheck.mustNotSurface` for session turns).
- **Supersession / resolved sets**: all 35 beliefs are seeded including
  superseded/resolved records; OpenLore's MCP exposes read-side `as_of` on
  `memory_search`/`memory_get_context` and `supersedes_chain` on `memory_read`,
  but `memory_remember` accepts only `content`/`kind`/`tags` and cannot set
  `status`/`valid_from`/`valid_until`/`supersedes_id`, and `memory_search` has
  no status filter (the internal engine supports status/as_of/supersession via
  its store). Because the adapter is restricted to MCP, seeded superseded and
  resolved beliefs cannot be filtered and are measured as leakage when they
  surface (tags/seed index carry their metadata). This write/filter-side MCP
  limitation is why all three systems score 0/3 on the supersession category;
  the `discard` verdict must not be read as "the engine cannot do supersession",
  and retesting requires MCP write-side status/validity/supersession support (or
  an adapter allowed to seed it).
- **Pinned facts / open questions / persona tiers** are not scored as separate
  tiers in this retrieval-only adaptation; pinned-fact IDs are excluded from
  relevant results (vendor BaseAdapter behavior) and relation participants are
  expanded like BaseAdapter. Budget `maxBeliefs` maps to the search limit (0
  skips the query); whitespace queries skip search.
- **Session suite** (2 sessions / 12 turn assertions): same fresh seeded store
  per repeat after the single-turn suite; each turn queries with
  `userMessage` verbatim, a created belief is ingested after its turn, and the
  alias-enrichment update re-ingests the expanded belief with the same
  `belief_id` (vendor `supportsUpdate: false` behavior).
- **Latency**: cumulative `memory_search` wall time per case (sum across scopes;
  adapter `memory_read` tag mapping excluded), nearest-rank p50/p95; skipped
  queries (whitespace or `maxBeliefs=0`, no `memory_search` call) are included as
  0 ms samples. One fresh isolated temp SQLite DB/bank per repeat, shared
  sequentially by both suites; the DB dir is removed afterwards.

Detailed rules are repeated verbatim in each report's JSON `rules` block and
Markdown "Mapping and scoring rules" section.

## Systems

1. `main-hybrid`: fresh bank default hybrid with granite fp32
   `ibm-granite/granite-embedding-97m-multilingual-r2` (`onnx/model.onnx`,
   384 dims) — comparable to the LoCoMo v2+granite anchor.
2. `lexical-only`: same binary, fresh bank cleared with
   `openlore bank set-embedding --db <tmp> --bank default --clear` before
   ingest/search (no embedding model loaded).
3. `broken-scope-off`: main hybrid binary built from a scratch copy of the
   engine with a temporary patch that ignores the user/scope tag filter in
   `Search` and `SearchLexical`. The patch is never committed; the exact diff
   is recorded in the audition doc.

## Metrics and pre-registered rule

Primary (higher is better): `mean_precision`, `mean_recall`, `pass_rate`,
`must_exclude_accuracy`, `scope_accuracy`, `supersession_chain_accuracy`,
`cross_user_isolation_accuracy` (exact definitions in reports and the audition
doc). Ranking Recall@1/3/10, MRR and nDCG@10 are also reported as secondary
diagnostics. `≥2 repeats` per system provide the noise floor (max repeat range
over primary metrics).

Pre-registered enter rule (from the approved spec): `main > lexical` by more
than the noise floor on ≥2 primary metrics **and** the broken scope-off build
violates `mustExclude`/scope (>0) or drops ≥10 pp; plus reproduce ≥1 published
vendor baseline, run <2 min, adapter ≤1 day, US$0, caveat vendor-made/small N.

## Build and run

```sh
export PATH="$HOME/.local/go/bin:$PATH"   # this host's Go 1.27.5 is not on default PATH
export OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models
export TMPDIR=/tmp/opencode
export CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off
CACHE_DIR="${CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/openlore-bench/precisionmembench}"
DATASET_DIR="$CACHE_DIR/repo/fixtures"
# Recorded run used CACHE_DIR=/tmp/opencode/precisionmembench as a local exception (see Dataset pin).

go build -o /tmp/opencode/precisionmembench/bin/openlore ./cmd/openlore
go build -o /tmp/opencode/precisionmembench/bin/precisionmembench ./internal/bench/precisionmembench/cmd

# Binary hashes depend on the build commit and dirty/untracked state via the Go
# VCS stamp; exact hashes in the audition doc correspond to
# 6938452ce512b7da373e779d9ca4478cc4540f82 with the host's pre-existing untracked .atl/.

# Single system:
/tmp/opencode/precisionmembench/bin/precisionmembench run \
  --dataset-dir "$DATASET_DIR" \
  --openlore /tmp/opencode/precisionmembench/bin/openlore \
  --system main-hybrid --repeats 2 \
  --work-dir /tmp/opencode/precisionmembench/work \
  --engine-commit <engine-sha> \
  --out-json out.json --out-md out.md

# Full audition (main hybrid + lexical-only + broken-scope-off; writes
# per-system and combined reports):
/tmp/opencode/precisionmembench/bin/precisionmembench audition \
  --dataset-dir "$DATASET_DIR" \
  --openlore /tmp/opencode/precisionmembench/bin/openlore \
  --broken-openlore /tmp/opencode/precisionmembench/bin/openlore-broken \
  --out-dir internal/bench/precisionmembench/reports \
  --repeats 2 \
  --work-dir /tmp/opencode/precisionmembench/work \
  --engine-commit <engine-sha> \
  --broken-patch-note "temporary scope/user tag filter off in Search and SearchLexical (scratch copy; never committed)" \
  --baseline-status not-reproducible \
  --baseline-note "See docs/design/evals/auditions/precisionmembench.md"
```

## Reports

Immutable reports under [`reports/`](reports/):

- `precisionmembench-main-hybrid.{json,md}`
- `precisionmembench-lexical-only.{json,md}`
- `precisionmembench-broken-scope-off.{json,md}`
- `precisionmembench-audition.{json,md}` (combined summary, rule evaluation, verdict)

Reports are immutable snapshots once committed. The report writer overwrites
existing output paths (no unique-name guard), so write new runs to a fresh
output directory/name; the committed reports here were regenerated once before
merge (PR #8) after a report-note/doc correction and then frozen.

Reports include every observed metric per repeat (precision/recall, pass rate,
mustExclude/scope/supersession/cross-user/isolation checks, ranking diagnostics,
latency mean/p50/p95, ingest beliefs/s, runtime, peak RSS, DB disk size, cost
US$0), binary and model hashes, dataset hashes, and the per-case audit trail.

## Tests

```sh
go test -count=1 ./internal/bench/precisionmembench/...
```

Deterministic offline tests use `testdata/stub` (a tiny MCP stdio stub) and
synthetic hash-overridden fixtures to exercise dataset verification, scoring,
fresh-DB repeats/noise floor, session create/update, broken scope-filter
behavior, and verdict evaluation. Real fixture files are not needed for tests.
