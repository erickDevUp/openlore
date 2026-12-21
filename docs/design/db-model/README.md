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
   se embebe (solo FTS5). Sin modelo configurado: solo FTS5.

## Pendiente de diseño

- Contrato MCP (tools y respuestas detalladas).
- Formato exacto de `banks.config_json` (ontología/taxonomía/extractor).
- Evals (al final del design).
