# MemoryAgentBench retrieval-only audition

External, non-official retrieval-only adaptation of
[`ai-hyz/MemoryAgentBench`](https://huggingface.co/datasets/ai-hyz/MemoryAgentBench)
(ICLR 2026) covering two parts:

- **LME(S\*)** (`longmemeval_s*` in `Accurate_Retrieval`): 5 shared dialogues,
  300 questions; each dialogue is ingested once into its own bank and gold
  retrieval is scored over `has_answer=true` turns. The committed
  `reports/lme.{json,md}` uses the declared split (first 2 question groups
  plus the first context session as a non-gold distractor per dialogue:
  10/300 questions scored over 230/6,440 turns); the full corpus is projected
  at ~11–13 h on this host — see the Commands section and
  `docs/design/evals/auditions/memoryagentbench.md`.
- **FactConsolidation SH/MH** (`Conflict_Resolution`, 6k and 32k): expected =
  latest fact per serial-supersession edge, forbidden = superseded versions;
  deterministic hit + zero-superseded-leak gates.

No reader LLM or judge is used: all reported numbers are retrieval-only.

## Dataset pins and cache

Raw files and the stdlib-readable extracted caches live outside the repo in
the contract cache path `$XDG_CACHE_HOME/openlore-bench/memoryagentbench/`
(on this host `XDG_CACHE_HOME=/tmp/opencode`, so the observed path is
`/tmp/opencode/openlore-bench/memoryagentbench/`; the harness falls back to
`os.UserCacheDir()/openlore-bench/memoryagentbench`, then the OS temp dir,
when `XDG_CACHE_HOME` is unset). Never committed:

- `ai-hyz/MemoryAgentBench` revision `7ea066982b140a19337e17e60d45d4076e042faf`
  (license MIT):
  - `data/Accurate_Retrieval-00000-of-00001.parquet`
    SHA-256 `56c3cd80fb6731a3e53cd1a6be3148f54df60ff2d290ee50e28f8acebf9655c1`
  - `data/Conflict_Resolution-00000-of-00001.parquet`
    SHA-256 `24d5c3f09ce0ce15625cb9f8a98f44f0d864ca6c94d7b4ad04eb697ca3a5ff45`
- Extracted JSONL caches (`extracted/lme_s_star.jsonl` SHA-256
  `dfc4448f305edf941d36dd7e40739dbfa8691fa06ff6620423618fdb00093f7b`,
  `extracted/factconsolidation.jsonl` SHA-256
  `2dd6abe188e48e63439da1d60471f969189d511132dbac2f37272531cf9bc89e`)
  produced from the parquet files by the documented one-time command in
  `dataset.go` (`ExtractCommand`, uses a scratch pyarrow venv outside the
  repo). The adapter verifies every pin on load.
- FactConsolidation ground truth uses the pinned MQuAKE triple map
  (`princeton-nlp/MQuAKE`, MIT license, Copyright (c) 2023 Princeton Natural
  Language Processing; commit
  `fb43dadc2d8cd19d08ce81c63d957b59deb3f3cd`, files `MQuAKE-CF.json` and
  `MQuAKE-CF-3k-v2.json`), ported from MemoryAgentBench
  `utils/audit_factconsolidation.py`.

## Shared-bank semantics (contract)

Every report legend declares OpenLore's multi-agent bank model: one local
shared bank for all agents, no per-agent ACLs/keys/private scopes; isolation
is enforced at bank level only (separate/forbidden bank) and by record tags
(`agent`/`session`/`project`); every agent can read/write everything in the
shared bank. This audition's fixtures use isolated fresh banks per
dialogue/depth/repeat (bank-level isolation). The declaration is stored in
`metadata.legend` (JSON) and rendered as the `Legend` line (Markdown).

## Systems

- `main-hybrid`: main binary, granite fp32
  (`ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`) +
  lexical FTS5 + RRF.
- `lexical-only`: main binary with bank embeddings cleared (`--clear`), no
  model loaded.
- `broken`: scratch engine binary under
  `/tmp/opencode/memoryagentbench-broken/` with a documented minimal patch
  (never committed):
  - LME(S\*): retrieval disabled (`Store.Search` returns empty; embeddings
    skipped at ingest).
  - FactConsolidation: `memoryTimeFilter.allows` ignores lifecycle/validity
    and `as_of`/supersession filters, so superseded facts leak.

FactConsolidation fixtures are seeded through the engine's
`Store.InsertEvent`/`Store.InsertMemory` API because MCP `memory_remember`
cannot express `supersedes_id`/`status`; retrieval and the negative control
run through the installed binary over MCP stdio. LME(S\*) ingest and search
both run through the binary over MCP stdio.

- Report: `internal/bench/memoryagentbench/reports/fc.json` / `.md`
- Report: `internal/bench/memoryagentbench/reports/lme.json` / `.md`

## Commands

```sh
# Build binaries (CGO disabled).
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o /tmp/opencode/memoryagentbench/bin/openlore ./cmd/openlore
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o /tmp/opencode/memoryagentbench/bin/memoryagentbench ./internal/bench/memoryagentbench/cmd/memoryagentbench

# FactConsolidation SH/MH x 6k/32k, 3 systems, 2 repeats.
OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models GOMAXPROCS=4 \
  /tmp/opencode/memoryagentbench/bin/memoryagentbench fc \
  --openlore /tmp/opencode/memoryagentbench/bin/openlore \
  --broken-openlore /tmp/opencode/memoryagentbench-broken/fc-supersession-bin/openlore \
  --systems main-hybrid,lexical-only,broken --repeats 2 \
  --work-dir /tmp/opencode/memoryagentbench/work-fc \
  --out-json internal/bench/memoryagentbench/reports/fc.json \
  --out-md internal/bench/memoryagentbench/reports/fc.md

# LME(S*) (full run is --lme-split-groups 0 --lme-split-sessions 0; the pre-registered >30 min
# ingest threshold triggers the documented split with --lme-split-groups 2 --lme-split-sessions 1:
# first 2 question groups per dialogue (10 questions) plus the first context session as distractor).
OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models GOMAXPROCS=4 \
  /tmp/opencode/memoryagentbench/bin/memoryagentbench lme \
  --openlore /tmp/opencode/memoryagentbench/bin/openlore \
  --broken-openlore /tmp/opencode/memoryagentbench-broken/lme-recency-bin/openlore \
  --systems main-hybrid,lexical-only,broken --repeats 2 --lme-split-groups 2 --lme-split-sessions 1 \
  --work-dir /tmp/opencode/memoryagentbench/work-lme \
  --out-json internal/bench/memoryagentbench/reports/lme.json \
  --out-md internal/bench/memoryagentbench/reports/lme.md

# Tests.
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go test -count=1 ./internal/bench/memoryagentbench/...
```

Reports refuse to overwrite existing files. The committed reports and the
audition verdict live in `docs/design/evals/auditions/memoryagentbench.md`.
