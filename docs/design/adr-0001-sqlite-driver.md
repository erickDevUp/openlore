# ADR-0001 — Pure-Go SQLite driver for OpenLore

- Status: accepted
- Date: 2026-12-21

## Context

OpenLore ships as a single pure-Go binary with cgo disabled (`CGO_ENABLED=0`). V1 needs SQLite with:

- FTS5 virtual tables using `tokenize = 'unicode61 remove_diacritics 2'`;
- `bm25()` ranking;
- external-content sync triggers (`INSERT` / `DELETE`, plus `UPDATE` to keep content in sync);
- WAL journal mode, `foreign_keys=ON` and `busy_timeout=5000` per connection.

## Options evaluated

1. **`modernc.org/sqlite` v1.64.0** (pure-Go transpiled SQLite, no cgo).
   - FTS5 is compiled into the default driver package; no build tags or connection hooks are needed.
   - Proven by `internal/infra/sqlite/fts_test.go`:
     - `TestFTS5TokenizerAndBM25`: unaccented `MATCH 'cafe'` finds `café` and `MATCH 'decision'` finds `decisión`; `bm25(events_fts)` ordering puts the dense/short document first; `memories_fts` and `kb_chunks_fts` also match accents and bm25 works.
     - `TestFTS5TriggersSyncInsertUpdateDelete`: insert/update/delete sync triggers work and FTS5 `integrity-check` passes on all three virtual tables.
   - `CGO_ENABLED=0 go test ./...` and `CGO_ENABLED=0 go build ./...` pass with this driver.
   - PRAGMAs applied per connection through the DSN (`_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)`), verified across multiple pooled connections in `TestOpenAppliesPragmas`.

2. **`github.com/ncruces/go-sqlite3` v0.39.0** (Wasm/wasm2go, pure Go).
   - Probed in an isolated scratch module with `sql.Open("sqlite3", path)`: `CREATE VIRTUAL TABLE ... USING fts5` failed with `sqlite3: SQL logic error: no such module: fts5`.
   - In v0.39.0 FTS5 is an optional extension (`ext/fts5`) that must be registered per connection through a `driver.Open` hook; that adds connection plumbing, and the project README notes higher memory use per Wasm connection.

## Decision

Use **`modernc.org/sqlite` v1.64.0** with `database/sql` driver name `sqlite`, wrapped by `internal/infra/sqlite.Open`, which appends the per-connection `_pragma` DSN parameters. FTS5 external-content tables use `content_rowid = 'rowid'` over the existing TEXT primary keys and are kept in sync by triggers.

## Consequences

- The binary builds with `CGO_ENABLED=0` and has no system SQLite dependency.
- `modernc.org/sqlite` pulls `modernc.org/libc` and increases build time/cache size; module versions are pinned in `go.mod`/`go.sum`.
- FTS5 support, tokenizer behavior, and sync triggers are regression-tested in `internal/infra/sqlite`.
