# OpenLore — diseño V1

Estado: implementado en V1 (código, tests y baseline de evals; este documento
resume el diseño cerrado). Última revisión: contrato MCP, embeddings y estado de
evals.
Modelo de datos: `docs/design/db-model/` (diagrama + leyenda + decisiones).

## 1. Alcance V1

Motor de memoria y KB en Go, local-first, usado por agentes vía **MCP + skill**.
Provee: historial de eventos, memorias derivadas con procedencia, KB curada con
búsqueda híbrida, búsqueda vectorial exacta (scan en Go) y aislamiento por bank.

Fuera de V1: extractor con LLM, reranker, índice ANN, grafo de entidades,
HTTP server con tokens, dreaming/self-improvement, aldea.

## 2. Arquitectura

Binarios pure Go, sin cgo (`CGO_ENABLED=0`); on Linux the current build
dynamically links glibc (glibc-based Linux required; not a static/musl-Alpine
binary):

- `openlore mcp` — servidor MCP por stdio (interfaz principal de agentes).
- `openlore kb import <archivo|carpeta>` — carga manual de KB (operador).
- `openlore bank set-embedding [--db <path>] [--bank <name|id>] [--model <id>] [--clear]` — enables a registered embedding config (default descriptor) and reindexes the bank, or clears it: lexical-only (no model). New banks already default to hybrid.
- `openlore model pull [--model <id>]` — forces download+load of a registered model (default granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`) into the model cache (`OPENLORE_MODEL_CACHE` or `~/.cache/openlore/models`), touches no DB, and prints the cache path/ready line; used by installer prefetch. `--model intfloat/multilingual-e5-small` selects e5 fp32; `--model-file`/`OPENLORE_MODEL_FILE` forces a registered ONNX candidate (e.g. e5 qint8 `onnx/model_qint8_avx512_vnni.onnx`).
- `openlore migrate` — migraciones embebidas (`embed.FS`).
- `openlore --version` — prints `openlore <version>` (`dev` by default; release builds inject the version with `-ldflags "-s -w -X main.version=<version>"`).
- `openlore-evals` — runner de evals retrieval-only A/B/C (dataset v1.1 actual, reportes JSON/Markdown).

Layout feature/infra real:

```
cmd/openlore/          CLI: migrate, kb import, bank set-embedding, model pull, mcp, --version
cmd/openlore-evals/    runner de evals A/B/C
internal/features/     banks, embeddings, events, knowledge, memory, tags
internal/mcp/          protocolo JSON-RPC 2.0 stdio + tools V1
internal/modelregistry/ descriptores de modelos de embeddings (registry)
internal/infra/        embeddings (hugot genérico), sqlite (driver pure-Go + migraciones)
internal/evals/        datasets/ (v1.1 actual, v1 archivo), reports/, README
docs/                  plan/, design/
```

Las features exponen contratos; `infra` los implementa. La identidad y permisos
los resuelve el adapter (stdio: un principal local con `OPENLORE_BANK` /
`OPENLORE_DB`); el core no confía en ids enviados por el modelo.

## 3. Aislamiento y configuración

`banks` es la unidad de aislamiento (opaca): un tenant, un usuario, un agente o
un mundo compartido. Las dimensiones (user, agent, session, project) son tags
en `record_tags`. No hay columnas fijas de identidad.

`banks.config_json` (todo opcional, defaults si falta):

```json
{
  "embedding": { "model": "ibm-granite/granite-embedding-97m-multilingual-r2", "dim": 384 },
  "extractor": null,
  "ontology": null,
  "retrieval": { "top_k": 10, "context_tokens": 800 }
}
```

New banks default to hybrid retrieval: `banks.DefaultConfig()` includes
`{"embedding":{"model":"ibm-granite/granite-embedding-97m-multilingual-r2","dim":384}}`, so
`EnsureBank` (used by `mcp`, `kb import`, `bank set-embedding`, and `openlore-evals` banks)
creates new banks with active embeddings. Existing banks keep their stored
config; a stored nil/absent `embedding` remains lexical-only until
`openlore bank set-embedding` is run once. `openlore bank set-embedding --clear`
is the explicit lexical-only (no model) opt-out. Los modelos soportados son
descriptores en `internal/modelregistry`; el default es granite fp32
(`ibm-granite/granite-embedding-97m-multilingual-r2`, dim 384, `onnx/model.onnx`
como primer candidato del descriptor); e5 fp32 (`intfloat/multilingual-e5-small`,
`onnx/model.onnx`) y e5 qint8 (`onnx/model_qint8_avx512_vnni.onnx` vía
`--model-file` / `OPENLORE_MODEL_FILE`) siguen seleccionables. Banks existentes con e5 cargan
sin cambios (el guard coincide en model id y dim), pero sus vectores están en
espacio e5 y las consultas nuevas se embeben en espacio granite, degradando la
recuperación: re-embebé con `openlore bank set-embedding --db <path> --bank
<name>` (nuevo default) o optá por `--clear`; no hay migración automática ni
reescritura de DBs.
`--model <id>` selecciona un descriptor registrado; un id no registrado o un
dim que no coincide con el descriptor se rechaza al iniciar MCP/`kb import`.
`extractor`/`ontology` son V1.5 (se ignoran en V1).

Operators enable or clear an existing bank's embedding config with
`openlore bank set-embedding` (`--clear` -> lexical-only (no model)). Enabling
loads the embedder first, activates the selected/default registered model
(default `ibm-granite/granite-embedding-97m-multilingual-r2` fp32, dim 384),
and reindexes active memories plus KB chunks; if loading or reindexing fails,
the previous config is restored (all-or-nothing). Existing embedding rows are
ignored after `--clear` until re-enabled, which reindexes again. The model cache
is `OPENLORE_MODEL_CACHE` or `~/.cache/openlore/models`; `openlore model pull`
prefetches/loads the ~390 MB fp32 model into that cache without touching any DB.
Under hugot v0.9.1, granite fp32 fails the ModernBERT dynamic-axes compile
(`axis #1 is dynamic ... BinaryOp (Add)`) and falls back to concrete
shapes/padding with a stdout warning; `6c1796e` isolates `openlore mcp` stdout
to JSON-RPC so the warning does not corrupt protocol output.
When a bank has active embeddings and the model cannot be loaded/downloaded at
startup, the error mentions the opt-out `openlore bank set-embedding --clear`.
Evals semantics are unchanged: the runner explicitly clears embedding config on
lexical systems' main/forbidden banks (A/B) and forbidden banks, leaving only
system C's main bank with embeddings; baseline reports stay identical.
Build/install scripts (installer default/`--local-embedding` prefetches the
recommended local embeddings model via `openlore model pull`; `--no-local-embedding`
is not recommended, skips it and warns that the model downloads on first use;
prefetch failure keeps the binary installed and exits non-zero; deterministic)
and the quickstart are documented in the README "Build / installation"
section.

## 4. Datos (resumen de decisiones cerradas)

1. **Toda memoria sale de un evento**: `memory_sources` la vincula a uno o más
   `events` (role `evidence|contradicts`, `quote` opcional).
2. **Tags genéricos**: `record_tags(bank_id, record_type, record_id, key, value)`,
   PK `(record_type, record_id, key)`; `record_type` = `event|memory|document`.
3. **Borrado**: borrar evento → borra `memory_sources`; memorias sin fuente →
   `retracted`. Borrar memoria/documento/chunk → cascada de tags, embeddings y
   FTS en el repositorio. `retention_until` usa la misma función.
4. **Feedback** = evento (`event_type=feedback`) con tags `target_type`,
   `target_id`, `rating`; `content` = comentario.
5. **Embeddings**: `embeddings(owner_type, owner_id, bank_id, model, dim, vector)`,
   PK `(owner_type, owner_id, model)`, vector float32 LE L2-normalizado.
   Modelo activo por bank; cambiar modelo = reindexar y podar viejos.
   Solo `memory` y `kb_chunk`; `events` no se embebe.

SQLite: WAL, `foreign_keys=ON`, `busy_timeout=5000`; ids ULID en texto; fechas
UTC ISO-8601; FTS5 con `unicode61 remove_diacritics 2` y triggers INSERT/DELETE.

## 5. Creación de memorias (V1, sin LLM)

`memory_remember` recibe contenido crudo + tags:

- sin `kind` → guarda solo el evento;
- con `kind` (ej. `fact|decision|preference|episode`) → guarda el evento **y**
  crea la memoria con el mismo texto, `kind` y fuente = ese evento.

La extracción automática con LLM queda para V1.5 (configurada por bank).

## 6. Recuperación

1. Filtros de `bank_id` y tags aplicados en ambas ramas.
2. Lexical: FTS5/BM25 sobre `events`, `memories` y `kb_chunks` (según búsqueda).
3. Semántica: cosine exacto en Go sobre `embeddings` del modelo activo del bank
   (scan; sin ANN en V1).
4. Fusión RRF `1/(60 + rank)`, top-k (default 10; configurable por bank).
5. Sin reranker en V1.
6. `memory_get_context`: busca memorias y eventos, deduplica, ordena por relevancia
   + recencia, arma líneas `- <contenido> (fuente: ...)` y corta al presupuesto
   de tokens (~chars/4). Usa `retrieval.context_tokens` del bank (default 800);
   el argumento explícito `tokens` lo sobreescribe y no tiene tope máximo (solo
   se valida que sea positivo). No usa LLM.

## 7. Contrato MCP V1

Todas las tools devuelven JSON.

| Tool | Entrada | Salida |
| --- | --- | --- |
| `memory_remember` | `content`, `kind?`, `tags?` | `{ event_ids }` |
| `memory_search` | `query`, `tags?`, `limit?`, `as_of?` | `{ items: [{ id, kind: "memory"\|"event", memory_kind, content, sources, score }] }` |
| `memory_get_context` | `query`, `tokens?`, `as_of?` | `{ context, used_ids, lineage? }` (`tokens` override del bank, sin tope máximo) |
| `memory_read` | `id` | envelope plano discriminado `{ record_type: "memory"\|"event", ...objeto completo..., tags, sources }` |
| `memory_record_feedback` | `target_type`, `target_id`, `rating`, `comment?` | `{ event_id }` |
| `kb_search` | `query`, `tags?`, `limit?` | `{ items: [{ document_id, source, title, heading_path, text, score }] }` |
| `kb_add` | `source`, `title?`, `content`, `tags?` | `{ document_id, chunks, status }` |
| `kb_remove` | `source` o `id` | `{ removed }` |

Notas de contrato:

- `memory_search` item: `kind` es el tipo de registro (`"memory"` o `"event"`),
  NO el kind de la memoria; `memory_kind` es `memories.kind` para memories y
  `null` para events. `sources` es la procedencia `memory_sources`
  (`[{event_id, role, quote}]`) para memories y siempre `[]` para events.
  `score` es higher-is-better: `-bm25` de la tabla FTS5 del item en banks solo
  léxicos, o el score RRF fusionado (`sum 1/(60+rank)`) cuando el bank tiene un
  modelo de embeddings activo. Orden: score desc, memory antes que event en
  empate, luego id. `items` es siempre un array (posible vacío).
- `memory_get_context`: si se envía `tokens`, sobreescribe
  `retrieval.context_tokens` del bank y no tiene tope máximo (solo debe ser
  >0); el default del bank es 800. `used_ids` es siempre un array. `lineage`
  aparece cuando se incluyen memorias y trae `sources` + `supersedes_chain`.
- `memory_search`/`memory_get_context` filtran vigencia/estado por defecto y
  aceptan `as_of` RFC3339 opcional (ver §11).
- `memory_read`: envelope plano discriminado; `record_type` es `"memory"` o
  `"event"`. Para memory devuelve todos los campos de `memories` + `tags`
  (mapa key/value) + `sources` con detalle del evento fuente (`event_id`,
  `role`, `quote`, `event_type`, `event_content`, `event_occurred_at`) +
  `supersedes_chain` (ancestros de viejo a nuevo, con sus propias `sources`).
  Para event devuelve todos los campos de `events` + `tags`. Exactamente una de
  las dos formas según `record_type`.
- `kb_search`: `title` y `heading_path` son nullable (`null` si no existen).

Errores: respuesta MCP con `isError: true` y mensaje corto legible.

## 8. KB

`kb_add` / `kb import`: normaliza el documento, lo parte en chunks (markdown por
títulos; texto plano por párrafos), guarda `kb_documents` + `kb_chunks`, y embeddings
si el bank tiene modelo. Reimportar mismo `source` reemplaza chunks/embeddings en
una transacción. Sin OCR, PDFs ni conectores en V1.

## 9. Skill / protocolo de uso (borrador)

- Antes de responder algo que dependa de historial/preferencias: `memory_get_context` (`tokens?` sobreescribe el default del bank, sin tope máximo).
- Para buscar puntual: `memory_search`; para el detalle de un resultado: `memory_read`.
- Para consultar conocimiento curado: `kb_search`.
- Después de un hecho/decisión/preferencia relevante: `memory_remember` con `kind`.
  Contenido crudo (mensajes, resultados) va sin `kind`. No guardar secretos.
- Si el usuario corrige o confirma algo: `memory_record_feedback`.

## 10. Estado de decisiones abiertas

Resuelto en V1:

- Modelo de embeddings: default `ibm-granite/granite-embedding-97m-multilingual-r2` fp32 (dim 384, `onnx/model.onnx`); e5 fp32/qint8 siguen seleccionables por `--model`/`--model-file`
  pure-Go con hugot/GoMLX; los modelos soportados son descriptores en
  `internal/modelregistry` y `--model <id>` selecciona otro registrado (ver §3).
- Dataset y métricas de evals: dataset v1.1 actual
  (`internal/evals/datasets/v1.1/cases.jsonl`) con pools expandidos; Recall@1/3/10, MRR
  y nDCG@10; baseline v1.1 en `internal/evals/reports/v1.1-baseline.{json,md}`; v1 queda
  como archivo histórico congelado. Ver `internal/evals/README.md`.
- El umbral de abstención no se calibra en V1: el benchmark es retrieval-only y
  no define métrica de rechazo (out-of-corpus no tiene pass/fail).

Pendiente para V1.5:

- Formato exacto de `ontology`/`extractor` y extracción automática con LLM.
- Calibración de abstención con corpus propio si se incorpora más adelante.

## 11. Auditoría de procedencia y vigencia temporal (post-V1)

La recuperación por defecto (`memory_search`, `memory_get_context`) filtra
memorias por vigencia y estado:

- `status` debe ser `active`.
- La ventana `[valid_from, valid_until)` debe cubrir `now` (UTC); `NULL` en
  cualquiera de los dos extremos significa sin límite. `valid_from` es
  inclusivo y `valid_until` exclusivo.

`memory_search` y `memory_get_context` aceptan `as_of` opcional (timestamp
RFC3339). Con `as_of`:

- la ventana de vigencia debe cubrir ese instante;
- una memoria `superseded` sigue siendo visible hasta que la memoria que la
  supersede sea efectiva en `as_of` (su `valid_from`, o `created_at` si no tiene
  `valid_from`); después queda excluida;
- `retracted` y `expired` se excluyen siempre.

Es un modelo simple de un solo eje temporal sobre la vigencia; el historial
bitemporal completo de cambios de estado queda fuera de alcance.

La procedencia es auditable:

- `memory_read` (memoria) agrega `supersedes_chain`: memorias ancestro de la más
  vieja a la más nueva (sin repetir la memoria leída), cada una con `id`, `kind`,
  `content`, `status`, `valid_from`, `valid_until`, `supersedes_id` y `sources`
  (eventos fuente con `role`, `quote`, tipo, contenido y fecha).
- `memory_get_context` agrega `lineage` (se omite si no incluye memorias): una
  entrada por memoria incluida en `used_ids`, en ese orden, con `id`, `sources`
  y `supersedes_chain`.
- `memory_read` por id no aplica el filtro de vigencia/estado; sirve para
  auditar memorias históricas.
