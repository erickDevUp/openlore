---
name: openlore
description: Protocolo para usar OpenLore vía MCP (memoria episódica, memorias derivadas, feedback y KB curada).
---

# OpenLore

OpenLore es un motor local-first (SQLite + FTS5 + embeddings opcionales) para
memoria episódica, memorias derivadas con procedencia y una base de conocimiento
curada. Toda operación está aislada por bank.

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
- Si el bank no tiene modelo de embeddings configurado, la búsqueda usa solo FTS5 (no descarga modelos).

## Herramientas V1 (8)

- `memory_get_context` (`query`, `tokens?`): antes de responder algo que dependa de historial o preferencias; devuelve `{context, used_ids}` con líneas `- <contenido> (fuente: <id>)` dentro del presupuesto de tokens.
- `memory_search` (`query`, `tags?`, `limit?`): búsqueda puntual de memorias y eventos; devuelve `{items}` con `id`, `kind`, `content`, `sources`, `score`.
- `memory_read` (`id`): detalle completo de una memoria o evento, con tags y fuentes, para profundizar un resultado de `memory_search`.
- `memory_remember` (`content`, `kind?`, `tags?`): guarda el hecho. Contenido crudo (mensajes, resultados) va sin `kind` (solo evento). Un hecho/decisión/preferencia relevante va con `kind` (por ejemplo `fact`, `decision`, `preference`, `episode`) para crear también la memoria derivada con procedencia.
- `memory_record_feedback` (`target_type`, `target_id`, `rating`, `comment?`): registra confirmaciones o correcciones sobre una memoria/evento (`target_type` = `memory` o `event`).
- `kb_search` (`query`, `tags?`, `limit?`): consulta la base de conocimiento curada; devuelve `{items}` de chunks con `document_id`, `source`, `title`, `heading_path`, `text`, `score`.
- `kb_add` (`source`, `title?`, `content`, `tags?`): carga o reemplaza un documento de la KB (markdown por títulos, texto por párrafos).
- `kb_remove` (`source` o `id`): elimina un documento de la KB; devuelve `{removed}`.

## Protocolo de uso

1. Antes de responder algo que dependa de historial o preferencias: `memory_get_context`.
2. Para buscar un dato puntual: `memory_search`; para ver tags/fuentes completas del resultado: `memory_read`.
3. Para consultar conocimiento curado: `kb_search`.
4. Después de un hecho, decisión o preferencia relevante: `memory_remember` con `kind`.
5. Contenido crudo (mensajes, resultados de herramientas, notas) va con `memory_remember` sin `kind`.
6. Si el usuario corrige o confirma algo: `memory_record_feedback` con el `target_id` correspondiente.
7. No guardar secretos, credenciales ni tokens.
8. Etiquetar con `tags` cuando ayude a filtrar (por proyecto, usuario o sesión), recordando que el bank ya aísla los datos.
