# OpenLore

Memory engine en Go: memoria episódica persistente, KB curada y búsqueda híbrida para agentes.
Local-first (SQLite + FTS5), interfaz MCP + skill; SDK/API como adapters.

Estado: **V1 implementado** (código, tests y baseline de evals). Requiere **Go 1.27.5**
y se construye con `CGO_ENABLED=0` (binarios pure Go). Incluye SQLite/FTS5,
memorias, KB con chunking, embeddings (`intfloat/multilingual-e5-small` pure-Go +
fake), búsqueda híbrida (RRF), contexto, CLI `kb import`, servidor MCP stdio
(`openlore mcp`) y runner de evals retrieval-only (`openlore-evals`, dataset v1.1
es/en/cross-lingual + baseline A/B/C). Fuera de V1: extractor LLM, reranker,
índice ANN, HTTP server, dreaming y aldea; ver limitaciones/caveats en
`evals/README.md` y el diseño en `docs/design/v1-design.md`.

## CLI

```sh
# Aplicar migraciones (idempotente)
openlore migrate [--db <path>]          # env OPENLORE_DB, default ./openlore.db

# Importar un archivo o una carpeta recursiva (.md, .markdown, .txt)
openlore kb import [--db <path>] [--bank <name>] <archivo|carpeta>
                                        # env OPENLORE_BANK, default bank "default"

# Servidor MCP por stdio (JSON-RPC 2.0, 8 tools V1)
openlore mcp [--db <path>] [--bank <name|id>]   # env OPENLORE_DB, OPENLORE_BANK

# Evaluación retrieval-only A/B/C sobre el dataset V1.1 (default actual)
openlore-evals [-cases <path>] [-out <dir>] [-name <base>] [-systems A,B,C]
               [-model-cache <dir>] [-format json,md]
```

`openlore-evals` corre A (sin memoria), B (solo FTS5, sin cargar modelo) y C
(híbrido FTS5 + `intfloat/multilingual-e5-small` + RRF) sobre casos es/en y
cross-lingual, con banks frescos por caso y fuga entre banks verificada. Genera
reportes JSON/Markdown con Recall@1/3/10, MRR, nDCG@10, leaks, latencia p50/p95 y
contexto por sistema overall, por categoría, por idioma, cross-lingual y por
sistema x idioma x categoría; schema, comandos, métricas, caveats y resultados
están en `evals/README.md` y `evals/reports/v1.1-baseline.{json,md}`.
B y C comparten la misma config de retrieval (`top_k=10`, `context_tokens=800`);
solo C agrega el modelo de embeddings.
Defaults: `-cases evals/datasets/v1.1/cases.jsonl`, `-out evals/reports`,
`-name v1.1-baseline`, `-systems A,B,C`, `-format json,md`; el cache del modelo
se toma de `-model-cache` o `OPENLORE_MODEL_CACHE` (nunca dentro del repo).
`evals/datasets/v1/cases.jsonl` y `evals/reports/v1-baseline.{json,md}` quedan
como archivo histórico congelado de v1.

Headline del baseline v1.1 (misma corrida/host, leaks=0 en A/B/C; runtime
310.68 s con `GOMAXPROCS=2`): en overall B vs C dá Recall@1/3/10
0.659/0.758/0.803 vs 0.750/0.909/0.939, MRR 0.716 vs 0.833 y nDCG@10
0.737 vs 0.859; en cross-lingual B vs C dá Recall@1/3/10 0.267/0.267/0.333 vs
0.467/0.933/1.000, MRR 0.280 vs 0.702 y nDCG@10 0.292 vs 0.778. Para memoria y
cross-lingual el claim honesto se apoya en MRR/nDCG y Recall@1/3 (no solo en
Recall@10, saturado en el pool chico de v1); v1.1 reporta el Recall@10 con pools
expandidos. Caveats: latencia dependiente de host/carga; contexto = tokens
estimados (chars/4) del top-10 entregado, NO el cap `retrieval.context_tokens`
del bank; solapamiento léxico sintético alto (direccional, no power); leaks=0 es
check de regresión (el bank forbidden nunca se consulta; out-of-corpus no tiene
métrica de rechazo); memoización de pasajes idénticos en una corrida (queries
nunca se cachean); en corridas combinadas A,B,C el modelo se inicializa una vez;
`model.file` vacío sin C; FTS de `kb_chunks` indexa solo texto (title/heading_path
no); atribución Beauty con procedencia mínima. Detalle completo en
`evals/README.md`.

`kb import` migra la base y crea el bank si no existe. Si el bank no tiene
modelo de embeddings configurado, solo usa FTS5 (no descarga modelo). Si tiene
`intfloat/multilingual-e5-small` (384, único id aceptado en V1), carga el modelo
pure-Go desde `OPENLORE_MODEL_CACHE` o `~/.cache/openlore/models` (nunca en el
repo).

`openlore mcp` aplica migraciones, resuelve el bank desde `OPENLORE_BANK`
(nombre o id, crea si no existe) y expone `memory_remember`, `memory_search`,
`memory_get_context`, `memory_read`, `memory_record_feedback`, `kb_search`,
`kb_add` y `kb_remove`. Sin modelo activo en el bank no carga el embedder; con un
modelo no soportado falla al inicio con error en stderr. En
`memory_get_context`, el argumento explícito `tokens` sobreescribe el default
`retrieval.context_tokens` del bank y no tiene tope máximo (solo debe ser >0).

Skill / protocolo de uso: `skills/openlore/SKILL.md`.

Tests: `CGO_ENABLED=0 go test ./...` (offline). El test real del modelo se
activa con `OPENLORE_TEST_EMBEDDINGS=1`.

## Docs

- `docs/plan/` — plan original (visión, arquitectura, V1, benchmark, roadmap).
- `docs/design/db-model/` — modelo de BD V1 (diagrama Excalidraw, PNG y README con leyenda y decisiones).
- `docs/design/v1-design.md` — diseño V1 implementado (arquitectura, contrato MCP, retrieval, skill).
- `evals/README.md` — dataset v1.1 actual (v1 archivo), runner A/B/C, métricas, caveats, límites y baseline real.
- `brand/` — identidad visual (brand kit).
