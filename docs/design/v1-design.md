# OpenLore — diseño V1

Estado: borrador para revisión. Nada de esto está implementado.
Modelo de datos: `docs/design/db-model/` (diagrama + leyenda + decisiones).

## 1. Alcance V1

Motor de memoria y KB en Go, local-first, usado por agentes vía **MCP + skill**.
Provee: historial de eventos, memorias derivadas con procedencia, KB curada con
búsqueda híbrida, búsqueda vectorial exacta (scan en Go) y aislamiento por bank.

Fuera de V1: extractor con LLM, reranker, índice ANN, grafo de entidades,
HTTP server con tokens, dreaming/self-improvement, aldea.

## 2. Arquitectura

Binario único `openlore` (pure Go, sin cgo):

- `openlore mcp` — servidor MCP por stdio (interfaz principal de agentes).
- `openlore kb import <archivo|carpeta>` — carga manual de KB (operador).
- `openlore migrate` — migraciones embebidas (`embed.FS`).

Layout feature/infra (convención de Beauty):

```
cmd/openlore/
internal/features/   banks, events, memory, knowledge, retrieval, mcp
internal/infra/      sqlite (driver pure-Go + migraciones), embeddings (hugot), config
docs/                plan/, design/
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
  "embedding": { "model": "multilingual-e5-small", "dim": 384 },
  "extractor": null,
  "ontology": null,
  "retrieval": { "top_k": 10, "context_tokens": 800 }
}
```

`embedding` ausente → solo FTS5. `extractor`/`ontology` son V1.5 (se ignoran en V1).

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
   de tokens (~chars/4). No usa LLM.

## 7. Contrato MCP V1

Todas las tools devuelven JSON.

| Tool | Entrada | Salida |
| --- | --- | --- |
| `memory_remember` | `content`, `kind?`, `tags?` | `{ event_ids }` |
| `memory_search` | `query`, `tags?`, `limit?` | `{ items: [{ id, kind, content, sources, score }] }` |
| `memory_get_context` | `query`, `tokens?` | `{ context, used_ids }` |
| `memory_read` | `id` | objeto completo + fuentes |
| `memory_record_feedback` | `target_type`, `target_id`, `rating`, `comment?` | `{ event_id }` |
| `kb_search` | `query`, `tags?`, `limit?` | `{ items: [{ document_id, source, title, heading_path, text, score }] }` |
| `kb_add` | `source`, `title?`, `content`, `tags?` | `{ document_id, chunks, status }` |
| `kb_remove` | `source` o `id` | `{ removed }` |

Errores: respuesta MCP con `isError: true` y mensaje corto legible.

## 8. KB

`kb_add` / `kb import`: normaliza el documento, lo parte en chunks (markdown por
títulos; texto plano por párrafos), guarda `kb_documents` + `kb_chunks`, y embeddings
si el bank tiene modelo. Reimportar mismo `source` reemplaza chunks/embeddings en
una transacción. Sin OCR, PDFs ni conectores en V1.

## 9. Skill / protocolo de uso (borrador)

- Antes de responder algo que dependa de historial/preferencias: `memory_get_context`.
- Para buscar puntual: `memory_search`; para el detalle de un resultado: `memory_read`.
- Para consultar conocimiento curado: `kb_search`.
- Después de un hecho/decisión/preferencia relevante: `memory_remember` con `kind`.
  Contenido crudo (mensajes, resultados) va sin `kind`. No guardar secretos.
- Si el usuario corrige o confirma algo: `memory_record_feedback`.

## 10. Abierto (a cerrar con evals / benchmark)

- Modelo de embeddings ONNX concreto para hugot pure-Go (multilingüe/español):
  se elige midiendo latencia y calidad; el umbral de abstención se calibra con el
  corpus propio (no se hereda de Beauty).
- Dataset y métricas de evals (secciones finales del design).
- Formato exacto de `ontology`/`extractor` (V1.5).
