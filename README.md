<div align="center">
  <img src="docs/brand/readme-hero.png" alt="OpenLore: memory your agents can cite. v0.2.0 beta." width="100%">
</div>

<p align="center">
  <a href="https://github.com/erickDevUp/openlore/releases/tag/v0.2.0"><img src="https://img.shields.io/badge/version-v0.2.0%20beta-C67C1E?style=flat-square&labelColor=1C1610" alt="version v0.2.0 beta"></a>
  <a href="https://openlore.pages.dev"><img src="https://img.shields.io/badge/site-openlore.pages.dev-C67C1E?style=flat-square&labelColor=1C1610" alt="website: openlore.pages.dev"></a>
  <img src="https://img.shields.io/badge/go-1.27.5-C67C1E?style=flat-square&labelColor=1C1610" alt="Go 1.27.5">
  <img src="https://img.shields.io/badge/interface-MCP%20over%20stdio-C67C1E?style=flat-square&labelColor=1C1610" alt="interface: MCP over stdio">
</p>

OpenLore is a local-first memory engine in Go: it records events, saves memories linked to their source events, and serves them over MCP stdio to any MCP client. One binary, one SQLite file.

Current status: **v0.2.0 beta**. Website: [openlore.pages.dev](https://openlore.pages.dev). Prebuilt archives for linux, darwin and windows (amd64 and arm64) are on the [v0.2.0 release](https://github.com/erickDevUp/openlore/releases/tag/v0.2.0).

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/erickDevUp/openlore/main/scripts/install.sh | sh
```

Windows and other targets: use the archives from the [v0.2.0 release](https://github.com/erickDevUp/openlore/releases/tag/v0.2.0) with `checksums.txt`. See [`docs/install.md`](docs/install.md) for pinning, offline and build-from-source details.

## Quickstart

```sh
openlore migrate
openlore kb import ./docs
openlore mcp
```

Point your MCP client at `openlore mcp`:

```json
{
  "mcpServers": {
    "openlore": {
      "command": "/path/to/openlore",
      "args": ["mcp"],
      "env": {
        "OPENLORE_DB": "/absolute/path/to/openlore.db",
        "OPENLORE_BANK": "default"
      }
    }
  }
}
```

The wrapper key (`mcpServers`) depends on the client. New banks default to hybrid retrieval with `ibm-granite/granite-embedding-97m-multilingual-r2` (fp32, dim 384; the model downloads once to the local cache). Embeddings options are in [`docs/cli.md`](docs/cli.md); MCP tools and the agent protocol are in [`skills/openlore/SKILL.md`](skills/openlore/SKILL.md).

## Docs

- [`skills/openlore/SKILL.md`](skills/openlore/SKILL.md): MCP tools, validity/`as_of`/provenance, agent protocol.
- [`docs/cli.md`](docs/cli.md): CLI commands, embeddings and model registry.
- [`docs/install.md`](docs/install.md): installer, Windows, build from source, glibc note.
- [`docs/release.md`](docs/release.md): release builds and maintainers workflow.
- [`CHANGELOG.md`](CHANGELOG.md): release notes and history.
- [`internal/evals/README.md`](internal/evals/README.md): retrieval evals, dataset, metrics and baseline.
- [`internal/bench/locomo/README.md`](internal/bench/locomo/README.md) and the [comparison article](internal/bench/locomo/articles/agent-memory-locomo-retrieval-comparison.md): external LoCoMo benchmark.
- [`docs/design/v1-design.md`](docs/design/v1-design.md): architecture and MCP contract; [`docs/design/db-model/`](docs/design/db-model/): database model diagram and decisions.
- [`docs/plan/`](docs/plan/) and [`docs/brand/`](docs/brand/): original plan and brand kit.

## Development

```sh
# Tests (offline)
CGO_ENABLED=0 go test ./...

# Real embedding model test (downloads the model to the cache)
OPENLORE_TEST_EMBEDDINGS=1 CGO_ENABLED=0 go test ./...
```

Build from source with `CGO_ENABLED=0 go build -o openlore ./cmd/openlore` (Go 1.27.5; glibc note in [`docs/install.md`](docs/install.md)).

## Limits in v0.2.0

Out of scope in v0.2.0: see the non-goals in [`docs/design/v1-design.md`](docs/design/v1-design.md).
