# OpenLore

Memory engine en Go: memoria episódica persistente, KB curada y búsqueda híbrida para agentes.
Local-first (SQLite + FTS5), interfaz MCP + skill; SDK/API como adapters.

Estado: V1 en progreso. Implementado: SQLite/FTS5, memorias, KB con chunking, embeddings
(E5-small pure-Go + fake), búsqueda híbrida (RRF), contexto, CLI `kb import`,
servidor MCP stdio (`openlore mcp`) y runner de evals retrieval-only
(`openlore-evals`, dataset V1 es/en/cross-lingual + baseline A/B/C).

## CLI

```sh
# Aplicar migraciones (idempotente)
openlore migrate [--db <path>]          # env OPENLORE_DB, default ./openlore.db

# Importar un archivo o una carpeta recursiva (.md, .markdown, .txt)
openlore kb import [--db <path>] [--bank <name>] <archivo|carpeta>
                                        # env OPENLORE_BANK, default bank "default"

# Servidor MCP por stdio (JSON-RPC 2.0, 8 tools V1)
openlore mcp [--db <path>] [--bank <name|id>]   # env OPENLORE_DB, OPENLORE_BANK

# Evaluación retrieval-only A/B/C sobre el dataset V1
openlore-evals [-cases <path>] [-out <dir>] [-name <base>] [-systems A,B,C]
               [-model-cache <dir>] [-format json,md]
```

`openlore-evals` corre A (sin memoria), B (solo FTS5, sin cargar modelo) y C
(híbrido FTS5 + `intfloat/multilingual-e5-small` + RRF) sobre casos es/en y
cross-lingual, con banks frescos por caso y fuga entre banks verificada. Genera
reportes JSON/Markdown con métricas por sistema overall, por categoría, por idioma,
cross-lingual y por sistema x idioma x categoría; schema, comandos, métricas,
límites y resultados del baseline real están en `evals/README.md` y
`evals/reports/v1-baseline.{json,md}`.
B y C comparten la misma config de retrieval (`top_k=10`, `context_tokens=800`);
solo C agrega el modelo de embeddings.
Defaults: `-cases evals/datasets/v1/cases.jsonl`, `-out evals/reports`,
`-name v1-baseline`, `-systems A,B,C`, `-format json,md`; el cache del modelo
se toma de `-model-cache` o `OPENLORE_MODEL_CACHE` (nunca dentro del repo).

`kb import` migra la base y crea el bank si no existe. Si el bank no tiene
modelo de embeddings configurado, solo usa FTS5 (no descarga modelo). Si tiene
`intfloat/multilingual-e5-small` (384), carga el modelo pure-Go desde
`OPENLORE_MODEL_CACHE` o `~/.cache/openlore/models` (nunca en el repo).

`openlore mcp` aplica migraciones, resuelve el bank desde `OPENLORE_BANK`
(nombre o id, crea si no existe) y expone `memory_remember`, `memory_search`,
`memory_get_context`, `memory_read`, `memory_record_feedback`, `kb_search`,
`kb_add` y `kb_remove`. Sin modelo activo en el bank no carga el embedder; con un
modelo no soportado falla al inicio con error en stderr.

Skill / protocolo de uso: `skills/openlore/SKILL.md`.

Tests: `CGO_ENABLED=0 go test ./...` (offline). El test real del modelo se
activa con `OPENLORE_TEST_EMBEDDINGS=1`.

## Docs

- `docs/plan/` — plan original (visión, arquitectura, V1, benchmark, roadmap).
- `docs/design/db-model/` — modelo de BD V1 (diagrama Excalidraw, PNG y README con leyenda y decisiones).
- `docs/design/v1-design.md` — diseño V1 (arquitectura, contrato MCP, retrieval, skill).
- `evals/README.md` — dataset V1, runner A/B/C, métricas, límites y baseline real.
- `brand/` — identidad visual (brand kit).
