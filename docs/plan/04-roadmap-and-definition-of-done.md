# Roadmap, prioridades y definición de terminado

## 1. Secuencia de trabajo

### Etapa 0 --- Auditoría de Skinker

Objetivo: saber qué se puede reutilizar realmente.

Entregables: - Diagrama de arquitectura actual. - Inventario de KB y
memoria. - Tests y fallos conocidos. - Datos de prueba anonimizados. -
Contratos que se pueden extraer.

### Etapa 1 --- V1 Memory Core

Objetivo: almacenamiento, aislamiento y recuperación fiables.

Entregables: - Core Go. - SQLite y migraciones. - Event log. -
FTS5/BM25. - Memorias derivadas con procedencia. - API mínima. - Tests
de aislamiento y permisos.

### Etapa 2 --- Agentes especializados

Objetivo: demostrar que el mismo motor puede servir a agentes con roles
y conocimiento diferentes.

Entregables: - Importador de KB. - Perfiles de agentes. - Políticas de
acceso. - Herramientas MCP. - Evaluación comparativa generalista vs
especializado.

### Etapa 3 --- Benchmark y hardening

Objetivo: medir la calidad real y estabilizar el sistema.

Entregables: - Dataset versionado. - Runner reproducible. - Métricas de
retrieval, respuesta, coste y latencia. - Informe de fallos. - Pruebas
de backup/restore y eliminación.

### Etapa 4 --- Aldea experimental

Objetivo: demostrar memoria privada, compartida y transferencia de
conocimiento.

Entregables: - Simulación pequeña. - Tres a cinco agentes. - Eventos
trazables. - Experimentos repetibles. - Panel de memoria y relaciones,
si el motor ya lo justifica.

### Etapa 5 --- V1.5 / V2

Objetivo: evolucionar de recuperación hacia aprendizaje.

-   Extracción de decisiones y experiencias.
-   Consolidación asíncrona.
-   Detección de contradicciones.
-   Procedimientos candidatos.
-   Dreaming por lotes o umbrales.
-   Evaluación antes de promover procedimientos.

### Etapa 6 --- Self-improvement controlado

Objetivo: demostrar mejoras verificables, no solo afirmar que el agente
aprende.

-   Definir tareas y métricas.
-   Generar hipótesis de mejora.
-   Probar nuevas estrategias contra una baseline.
-   Promover solo si superan criterios.
-   Versionar y permitir rollback.
-   Vigilar regresiones en otras tareas.

## 2. Prioridad técnica

Orden sugerido:

1.  Integridad y aislamiento de datos.
2.  Recuperación fiable.
3.  Procedencia.
4.  Evaluación.
5.  Integración MCP/API.
6.  Especialización de agentes.
7.  Aprendizaje y Dreaming.
8.  Adaptadores de harness.
9.  Self-improvement.

No priorizar grafos complejos, agentes internos autónomos o
infraestructura distribuida antes de tener resultados que los
justifiquen.

## 3. Definition of Done para V1

### Funcionalidad

-   Se guardan eventos originales.
-   Se buscan y leen eventos.
-   Se guardan recuerdos derivados.
-   Se mantiene procedencia.
-   Se obtiene contexto limitado y relevante.
-   Se actualiza y elimina información.

### Calidad

-   Dataset y benchmark versionados.
-   Resultados repetibles.
-   Fallos clasificados.
-   Recuperación medida por categoría.
-   Coste y latencia medidos.

### Seguridad

-   Namespaces aislados.
-   Permisos verificados en servidor.
-   Pruebas contra acceso cruzado.
-   Política de retención y eliminación.
-   Secretos filtrados/redactados.

### Operación

-   Instalación documentada.
-   Configuración validada.
-   Logs útiles.
-   Backup y restore probados.
-   Migraciones versionadas.
-   Errores y timeouts controlados.

### Integración

-   MCP conectado a un agente de prueba.
-   API documentada.
-   Ejemplo mínimo de agente especializado.
-   Skinker productivo no depende del nuevo motor todavía.

## 4. Riesgos principales

  -----------------------------------------------------------------------
  Riesgo                              Mitigación
  ----------------------------------- -----------------------------------
  Guardar demasiado historial         Retención, filtros, límites y
                                      políticas por tipo de dato.

  Recuperación lenta con historiales  Índices, filtros temporales,
  grandes                             paginación y benchmarks.

  Resúmenes incorrectos               Procedencia, versionado y lectura
                                      de evidencia original.

  Conocimiento obsoleto               Separar estado actual de eventos
                                      históricos.

  Fuga entre agentes                  Namespaces y autorización en
                                      servidor.

  LLM no usa MCP                      SDK/adapters e integración más
                                      profunda cuando haga falta.

  Self-improvement que empeora tareas Evaluación, versionado, canary y
                                      rollback.

  Aldea consume demasiado tiempo      Limitarla a experimentos que
                                      validen una hipótesis concreta.

  Migrar Skinker demasiado pronto     Mantenerlo independiente hasta
                                      superar criterios de aceptación.
  -----------------------------------------------------------------------

## 5. Regla de enfoque

Durante V1, cada funcionalidad debe responder a una de estas preguntas:

-   ¿Mejora la capacidad de conservar evidencia?
-   ¿Mejora la recuperación?
-   ¿Mejora la fiabilidad o privacidad?
-   ¿Permite medir una hipótesis?
-   ¿Permite especializar un agente de forma reproducible?

Si no responde a ninguna, probablemente puede esperar.

## Post-V1 relevance roadmap (2026-12-21)

Verified context: V1 is merged to `main` (`a53a617`). The viable wedge is narrow:
Go/SQLite local-first, a single binary, no LLM extraction in the write/read path,
provenance derived from original events, and retrieval-only offline es/en evals
that measure provenance, temporal validity, and bank isolation.

Order of work:

1. **Provenance and auditable temporal validity first.** This slice makes the
   existing schema auditable at retrieval time: default search/context excludes
   memories outside their validity window and memories with status
   `superseded`, `retracted`, or `expired`; optional `as_of` retrieves memories
   valid at an instant while excluding superseded chains replaced by then;
   `memory_read` and context expose provenance sources (source events with
   roles) and the supersedes chain.
2. **Open reproducible evals second.** Scope: a benchmark adapter interface so
   external engines can run retrieval-only, offline, on es/en datasets with
   provenance, temporal, and isolation categories. Generic open leaderboards
   are not the goal; reproducible local comparison is.
3. **Portability as the entry door.** Scope: importers that preserve provenance
   and validity windows, not just plain text, so migrated memories remain
   auditable.

Graph condition: add explicit `entities`/`relations` tables inside SQLite only
when eval evidence shows entity multi-hop failures that the implicit graph
(`memories.supersedes_id` + `memory_sources`, traversable with recursive CTEs)
cannot answer. No external graph database and no new entity/relation tables in
this slice.

Non-goals: no LLM in the write or read path, no standalone graph service, and no
distributed infrastructure.
