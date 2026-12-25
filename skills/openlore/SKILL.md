---
name: openlore
description: Protocolo para usar OpenLore vía MCP (memoria episódica, memorias derivadas, feedback y KB curada).
---

# OpenLore

OpenLore es un motor local-first (SQLite + FTS5; new banks default to hybrid
retrieval with embeddings) para memoria episódica, memorias derivadas con
procedencia y una base de conocimiento curada. Toda operación está aislada por
bank.

## Conexión (MCP stdio)

Configurar el cliente MCP para lanzar el binario local:

```json
{
  "command": "openlore",
  "args": ["mcp"],
  "env": {
    "OPENLORE_DB": "./openlore.db",
    "OPENLORE_BANK": "default"
  }
}
```

- `openlore mcp` habla JSON-RPC 2.0 por stdio (un objeto JSON por línea).
- `OPENLORE_DB` elige el archivo SQLite (default `./openlore.db`); el servidor aplica migraciones al iniciar.
- `OPENLORE_BANK` elige el bank por nombre o id (default `"default"`); se crea si no existe.
- El bank lo resuelve el servidor desde el entorno, nunca desde los argumentos de la tool. No envíes `bank_id`: los datos de otro bank no son visibles ni sobrescribibles.
- New banks default to hybrid retrieval (FTS5 + `ibm-granite/granite-embedding-97m-multilingual-r2`, fp32 `onnx/model.onnx`, dim 384). Existing/legacy banks keep their stored config; a bank with
  nil/absent embedding stays lexical-only until `openlore bank set-embedding`
  is run once. `openlore bank set-embedding --clear` is the explicit opt-out:
  lexical-only (no model). A lexical-only bank never loads the model.
- Existing e5 banks (`intfloat/multilingual-e5-small`, dim 384) still load
  unchanged because the guard matches model id and dim, but their stored
  vectors are in e5 space while new queries embed in granite space, so
  retrieval quality degrades. Re-embed with
  `openlore bank set-embedding --db <path> --bank <name>` (uses the new
  default) or opt out with `--clear`; no automatic migration or DB rewrite.

## Hybrid retrieval and `bank set-embedding` (operator CLI)

Embeddings are configured per bank from the CLI, not from MCP tools:

```sh
openlore bank set-embedding [--db <path>] [--bank <name|id>] [--model <id>]
openlore bank set-embedding [--db <path>] [--bank <name|id>] --clear
openlore model pull [--model <id>]
openlore --version
```

- New banks created by `mcp`, `kb import` or `bank set-embedding` default to
  hybrid retrieval. `bank set-embedding` is for existing/legacy banks or to
  re-enable after `--clear`; `--clear` is the explicit lexical-only (no model)
  opt-out.
- `--db` / `--bank` override `OPENLORE_DB` / `OPENLORE_BANK` (defaults:
  `./openlore.db` and bank `"default"`). The command applies migrations and
  resolves the bank like `mcp` (existing id/name, else creates it).
- Supported models come from the descriptor registry; the default is
  `ibm-granite/granite-embedding-97m-multilingual-r2` fp32
  (`onnx/model.onnx` first candidate, dim 384, CLS pooling, no prefixes).
  `intfloat/multilingual-e5-small` remains selectable via `--model`
  (dim 384, fp32 `onnx/model.onnx`, mean pooling, query/passage prefixes),
  and `--model-file` / `OPENLORE_MODEL_FILE` forces a registered ONNX
  candidate such as e5 qint8 `onnx/model_qint8_avx512_vnni.onnx` or granite
  qint8 `onnx/model_quint8_avx2.onnx`. A bank declaring an unregistered model
  or a mismatched dim fails at startup with a clear error.
- Enabling loads the embedder first, activates the config, then reindexes
  active memories and KB chunks (all-or-nothing: if reindexing fails, the
  previous embedding config is restored and the command exits non-zero). On
  success it prints
  `openlore: bank "X": embeddings enabled (ibm-granite/granite-embedding-97m-multilingual-r2, 384); indexed N memories, M chunks`.
- `--clear` sets the embedding config to nil and prints
  `openlore: bank "X": embeddings disabled; search is lexical-only (no model)`.
  Existing embedding rows are ignored until re-enabled; re-enabling reindexes
  the bank.
- `openlore model pull` forces download+load of the model into the configured
  cache (`OPENLORE_MODEL_CACHE` or `~/.cache/openlore/models`; never the
  repository), touches no database, and prints
  `openlore: model ibm-granite/granite-embedding-97m-multilingual-r2 ready in <dir>` (non-zero
  with a clear error on failure). It prefetches the ~390 MB fp32 model/tokenizer
  files used by pure-Go in-process inference so the first MCP connection does
  not wait for the download. Under hugot v0.9.1 granite fp32 falls back from
  dynamic axes to concrete shapes with a warning; `6c1796e` keeps `openlore
  mcp` stdout exclusive to JSON-RPC so the warning does not corrupt it.
- If a bank has active embeddings and the model cannot be loaded/downloaded at
  startup, the error mentions the opt-out `openlore bank set-embedding --clear`.
- `openlore --version` prints one line: `openlore <version>` (`dev` by
  default; release builds inject the version).
- Build/install: `scripts/build-release.sh <version>` and `scripts/install.sh`
  (`--from-dist dist` for local/offline, or the release mode that downloads
  from GitHub Releases; the `curl | sh` path assumes a public repo).
  Behavior is deterministic. By default, and with
  `--local-embedding` (recommended), the installer runs the installed
  `openlore model pull` and prints before the pull that local embeddings are
  the recommended install: the model (~390 MB, one-time download to the cache)
  enables hybrid semantic + lexical retrieval, and `--no-local-embedding`
  skips it. `--no-local-embedding` (not recommended) installs the binary only
  and prints a clear notice that skipping the recommended local embeddings
  means the model will download on first use (unless a bank is opted out with
  `openlore bank set-embedding --clear`) and that `openlore model pull` can be
  run anytime. If the prefetch pull fails (e.g. offline), the binary stays
  installed, the installer prints a clear error with the retry hint
  `openlore model pull` and mentions `--no-local-embedding` skips the download,
  and exits non-zero. Quickstart: install (recommended local embeddings
  prefetched by default; `--no-local-embedding` skips it) -> `migrate` ->
  `kb import` (hybrid by default) -> `mcp`. See the README "Build /
  installation" and "Enable hybrid retrieval on a bank" sections.

## Herramientas V1 (8)

V1 no incluye extractor LLM, reranker, índice ANN, HTTP server ni herramientas fuera de esta lista. No prometas capacidades fuera de V1.

- `memory_get_context` (`query`, `tokens?`, `as_of?`): antes de responder algo que dependa de historial o preferencias; devuelve `{context, used_ids, lineage?}` con líneas `- <contenido> (fuente: <id>)`. Usa `retrieval.context_tokens` del bank (default 800); si envías `tokens`, sobreescribe el default y no tiene tope máximo (solo debe ser >0). Filtra vigencia/estado por defecto; `as_of` RFC3339 consulta validez histórica. `lineage` (cuando hay memorias) trae `sources` y `supersedes_chain` por memoria incluida.
- `memory_search` (`query`, `tags?`, `limit?`, `as_of?`): búsqueda puntual de memorias y eventos por keywords relevantes; pasa 2-3 keywords distintivas en el idioma de las memorias (traduce la pregunta si hace falta), no la pregunta completa; los resultados pueden ser parciales y conviene volver a buscar con otras keywords si falta algo. Devuelve `{items}` con `id`, `kind` (`"memory"` o `"event"`, tipo de registro, NO el kind de la memoria), `memory_kind` (kind de la memoria o `null` para events), `content`, `sources` (procedencia `memory_sources` en memories; siempre `[]` en events) y `score` (higher-is-better: `-bm25` léxico o score RRF fusionado si el bank tiene embeddings). Por defecto solo memorias `active` vigentes ahora; `as_of` RFC3339 consulta validez histórica (superseded reemplazadas por entonces excluidas; retracted/expired siempre excluidas).
- `memory_read` (`id`): devuelve un envelope plano discriminado `{record_type: "memory"|"event", ...objeto completo..., tags, sources, supersedes_chain}`. Si `record_type` es `memory`, incluye campos completos de la memoria, `tags`, `sources` con detalle del evento fuente y `supersedes_chain` (ancestros con sus fuentes); si es `event`, incluye campos completos del evento y `tags`. No filtra vigencia/estado: sirve para auditar memorias históricas. Úsalo para profundizar un resultado de `memory_search`.
- `memory_remember` (`content`, `kind?`, `tags?`): guarda el hecho. Contenido crudo (mensajes, resultados) va sin `kind` (solo evento). Un hecho/decisión/preferencia relevante va con `kind` (por ejemplo `fact`, `decision`, `preference`, `episode`) para crear también la memoria derivada con procedencia.
- `memory_record_feedback` (`target_type`, `target_id`, `rating`, `comment?`): registra confirmaciones o correcciones sobre una memoria/evento (`target_type` = `memory` o `event`).
- `kb_search` (`query`, `tags?`, `limit?`): consulta la base de conocimiento curada; devuelve `{items}` de chunks con `document_id`, `source`, `title` (nullable), `heading_path` (nullable), `text`, `score`.
- `kb_add` (`source`, `title?`, `content`, `tags?`): carga o reemplaza un documento de la KB (markdown por títulos, texto por párrafos).
- `kb_remove` (`source` o `id`): elimina un documento de la KB; devuelve `{removed}`.

## Protocolo de uso

1. Antes de responder algo que dependa de historial o preferencias: `memory_get_context`.
2. Para buscar un dato puntual: `memory_search` con 2-3 keywords distintivas en el idioma de las memorias (no la pregunta completa; los resultados pueden ser parciales, reintentá con otras keywords si falta algo); para ver tags/fuentes completas del resultado: `memory_read`.
3. Para consultar conocimiento curado: `kb_search`.
4. Después de un hecho, decisión o preferencia relevante: `memory_remember` con `kind`.
5. Contenido crudo (mensajes, resultados de herramientas, notas) va con `memory_remember` sin `kind`.
6. Si el usuario corrige o confirma algo: `memory_record_feedback` con el `target_id` correspondiente.
7. No guardar secretos, credenciales ni tokens.
8. Etiquetar con `tags` cuando ayude a filtrar (por proyecto, usuario o sesión), recordando que el bank ya aísla los datos.
