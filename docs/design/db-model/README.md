# OpenLore — modelo de base de datos (V1)

Diagrama editable: `db-model.excalidraw` · Render: `db-model.png`

## Leyenda

- **Flecha continua = FK real** (integridad referencial en SQLite).
- **Flecha discontinua violeta = relación lógica sin FK**: polimórfica
  (`record_tags`, `embeddings`), trigger de FTS5, o modelo diferido (V1.5).
- **Rectángulo = tabla o virtual table.** El bloque grande con fondo de color
  es solo agrupación por dominio (no es una tabla).
- `PK` = clave primaria · `FK` = clave foránea · `UNIQUE` = restricción única.
- **No se dibujan las flechas hacia `banks.id`**: toda tabla con `bank_id`
  tiene FK real → `banks.id`.
- **V1.5** = modelado pero diferido (todavía no se implementa en V1).

## Decisiones cerradas

1. **Toda memoria sale de un evento**: `memory_sources` une `memories` ↔
   `events` (role + quote). Un save explícito primero crea el evento.
2. **Tags genéricos**: `record_tags` con `PK(record_type, record_id, key)`,
   un valor por clave; `record_type` = event | memory | document (chunks
   heredan del documento). Índice `(bank_id, key, value)`.
3. **Borrado**: borrar evento → borra `memory_sources`; memorias sin fuente →
   `retracted`. Borrar memoria/documento/chunk → cascada de tags, embeddings
   y FTS por el repositorio. `retention_until` usa la misma función.
4. **Feedback = evento** (`event_type=feedback`), con tags `target_type`,
   `target_id`, `rating`; `content` = comment.
5. **Embeddings**: `PK(owner_type, owner_id, model)`; modelo activo por bank en
   `banks.config_json`; cambiar modelo = reindexar y podar viejos. `events` no
   se embebe (solo FTS5). New banks default to hybrid with granite fp32
   `ibm-granite/granite-embedding-97m-multilingual-r2` (dim 384; e5 fp32/qint8
   remain selectable via `--model`/`OPENLORE_MODEL_FILE`). Existing banks keep their
   stored config, and a nil/absent embedding is lexical-only. `openlore bank
   set-embedding --clear` is the explicit lexical-only (no model) opt-out.
   Existing e5 banks still load (guard matches model+dim) but their vectors are
   in e5 space while new queries embed in granite space; re-embed with
   `openlore bank set-embedding --db <path> --bank <name>` (no automatic
   migration).

## Decisiones implementadas (antes pendientes)

- **Contrato MCP V1:** implementado en `internal/mcp`; tools y respuestas
  detalladas (incluido `memory_search`, `memory_read` y `memory_get_context`)
  están en `docs/design/v1-design.md` §7.
- **`banks.config_json`:** implementado en `internal/features/banks` e
  `internal/infra/sqlite`. V1 admite `embedding` opcional con un modelo
  registrado en `internal/modelregistry` (default granite fp32
  `ibm-granite/granite-embedding-97m-multilingual-r2`, dim 384, `onnx/model.onnx`;
  e5 fp32/qint8 siguen seleccionables con `--model`/`OPENLORE_MODEL_FILE`; un id no registrado o un dim que no coincide con el descriptor se
  rechaza al iniciar MCP o `kb import`) y `retrieval` (`top_k=10`,
  `context_tokens=800` por defecto). `extractor`/`ontology` son V1.5 y se
  ignoran en V1. `openlore bank set-embedding` sets the selected registered
  embedding config and reindexes active/superseded memories + KB chunks (restoring the
  previous config on failure); `--clear` sets `embedding` to nil (lexical-only
  (no model)) and existing embedding rows are ignored until re-enabled. New
  banks default to granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2`
  (dim 384); existing e5 banks still load unchanged (model+dim guard) but their
  stored vectors are e5-space while new queries embed in granite-space
  (quality degrades) — re-embed with `openlore bank set-embedding --db <path>
  --bank <name>` or opt out with `--clear`; old banks with
  nil embedding become hybrid only after running `openlore bank set-embedding`
  once. Referencia: `docs/design/v1-design.md` §3.
- **Evals:** implementadas y documentadas en `internal/evals/README.md`; baseline
  actual v1.1 en `internal/evals/reports/v1.1-baseline.{json,md}` con Recall@1/3/10,
  MRR, nDCG@10, fugas, latencia y contexto; dataset v1 y reportes v1 quedan
  congelados como archivo histórico.
