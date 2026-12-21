# V1 --- partir de Skinker y construir el primer Memory Engine

## 1. Objetivo de V1

Construir una primera versión independiente del Memory Engine
reutilizando el conocimiento técnico y los componentes ya desarrollados
para Skinker: su KB, la implementación de memoria persistente y
episódica, y los casos reales que surjan del agente de skincare.

V1 no tiene que resolver self-improvement. Debe demostrar que puede:

-   Recibir eventos de uno o varios agentes.
-   Guardar historial original y metadatos.
-   Recuperar contexto y experiencias relevantes.
-   Mantener conocimiento derivado con procedencia.
-   Especializar agentes mediante contexto de dominio, rol y
    procedimientos.
-   Aislar namespaces y agentes.
-   Exponer capacidades mediante MCP/API.
-   Medirse con un benchmark inicial reproducible.

**Importante:** Skinker puede seguir funcionando con su memoria actual.
La extracción al nuevo motor debe hacerse en paralelo y mediante
adaptadores; no se reemplaza producción hasta que el motor supere
pruebas y exista una razón clara para migrar.

## 2. Fase 0 --- inventario y auditoría de lo existente

Antes de copiar código, documentar lo que realmente existe.

### Inventariar en Skinker

-   Esquema y almacenamiento de la KB.
-   Fuentes de datos y proceso de ingestión.
-   Memoria persistente: qué guarda, cuándo y cómo actualiza.
-   Memoria episódica: granularidad, formato, retención.
-   Estrategia de retrieval y ranking.
-   Cómo se construye el contexto del prompt.
-   Separación por tienda y cliente.
-   Manejo de cambios, contradicciones y eliminación.
-   Logs disponibles para reconstruir conversaciones y tool calls.
-   Tests existentes y fallos conocidos.

### Entregables

-   `skinker-current-architecture.md`
-   Diagrama de flujo de ingestión y recuperación.
-   Inventario de tablas/colecciones y contratos.
-   Lista de componentes reutilizables, adaptables o que conviene
    reescribir.
-   Lista de riesgos de privacidad y aislamiento.

No asumir que un componente está listo solo porque está implementado:
distinguir `implemented`, `tested`, `validated in production`.

## 3. Fase 1 --- contratos y namespaces

Definir contratos independientes de Skinker.

Entidades principales:

-   Organization / Tenant
-   User
-   Agent
-   Namespace
-   Session
-   Event
-   Memory
-   Source reference

Un namespace debe determinar el límite de aislamiento. Un agente puede
tener memoria privada y acceso a memoria compartida, pero nunca acceder
a la memoria privada de otro agente sin autorización explícita.

Definir operaciones iniciales:

-   `remember_event`
-   `search_events`
-   `read_event`
-   `get_context`
-   `save_memory`
-   `update_memory`
-   `delete_memory`
-   `record_feedback`

No hace falta exponer todas las operaciones internas por MCP desde el
primer día.

## 4. Fase 2 --- almacenamiento y recuperación

### V1 mínima

-   SQLite.
-   Tabla de eventos originales.
-   FTS5 para full-text y ranking BM25.
-   Metadatos relacionales y filtros por namespace.
-   Memorias derivadas con referencias a eventos.
-   API de lectura y escritura.
-   Migraciones y backups.
-   Límites de consulta, paginación y timeouts.

### Decisión sobre embeddings

No introducir sqlite-vec solo por completitud arquitectónica. Primero
medir FTS5/BM25 en los casos de uso. Añadir recuperación semántica si el
benchmark identifica consultas que lexical search no resuelve bien.

Si se incorpora sqlite-vec, evaluar compatibilidad con el driver Go,
empaquetado, builds por plataforma, persistencia, recall y latencia.

### Invariantes

-   Un evento original no se sobrescribe para producir un resumen.
-   Todo recuerdo derivado tiene procedencia.
-   Cada consulta aplica el namespace y los permisos antes de devolver
    datos.
-   Una actualización crea historial o una nueva versión cuando el
    cambio sea significativo.
-   El estado actual y el historial son consultables por separado.

## 5. Fase 3 --- reutilizar la KB de Skinker para especializar agentes

La KB no debe confundirse con la memoria. Tratarla como un paquete de
conocimiento de dominio importable.

### Preparar una KB de dominio

-   Normalizar documentos y productos.
-   Añadir source, version, updated_at y tipo de contenido.
-   Separar información estable de datos dinámicos.
-   Definir cómo se actualiza y cómo se invalida contenido antiguo.
-   Conservar IDs y referencias de origen durante la importación.

### Especialización de agentes

Crear perfiles declarativos para agentes especializados. Por ejemplo:

-   Asesor de productos.
-   Agente de soporte/políticas.
-   Agente de seguimiento/posventa.
-   Agente coordinador.

Cada perfil define:

-   Rol y alcance.
-   Herramientas autorizadas.
-   KB o colecciones que puede consultar.
-   Memorias que puede leer y escribir.
-   Procedimientos disponibles.
-   Límites y condiciones de escalado a humano.

La especialización debe venir de instrucciones, herramientas, permisos,
conocimiento y procedimientos evaluables; no de acumular todo en el
prompt.

### Prueba útil

Ejecutar el mismo conjunto de tareas con: 1. Agente general sin KB
especializada. 2. Agente con KB. 3. Agente con KB + memoria episódica.
4. Agente con KB + memoria + perfil/procedimientos especializados.

Medir calidad, groundedness, recuperación correcta, coste y latencia.

## 6. Fase 4 --- MCP y API

Exponer herramientas MCP pequeñas y bien delimitadas:

-   `memory_search`
-   `memory_read`
-   `memory_remember`
-   `memory_get_context`
-   `memory_record_feedback`

El servidor debe obtener identidad y permisos de una sesión autenticada,
no confiar en un `tenant_id` arbitrario enviado por el modelo.

Mantener API/SDK para aplicaciones que quieran guardar eventos
automáticamente y controlar el flujo de recuperación.

## 7. Fase 5 --- integración experimental

Conectar un agente de prueba al Memory Engine sin reemplazar la memoria
productiva de Skinker.

-   Importar un conjunto de datos anonimizado o sintético.
-   Comparar resultados con la implementación actual.
-   Observar fallos de recuperación y contaminación entre namespaces.
-   Probar reinicios, backups y restauración.
-   Medir latencia y coste de tokens.
-   Mantener feature flag y rollback.

La integración con clientes reales debe esperar a que el motor pase los
criterios de aceptación.

## 8. Fuera del alcance de V1

-   Self-improvement autónomo.
-   Auto-modificación de prompts de producción.
-   Dreaming complejo con múltiples agentes.
-   Grafo de conocimiento completo.
-   Sistema distribuido multi-región.
-   Control del harness de terceros.
-   Migración obligatoria de Skinker.
-   Aldea completa con economía y simulación complejas.

## 9. Criterios de salida de V1

V1 se considera lista para experimentación externa cuando:

-   Los datos están aislados correctamente.
-   Se pueden guardar y recuperar eventos originales.
-   La búsqueda devuelve resultados relevantes en el benchmark inicial.
-   Los recuerdos derivados conservan procedencia.
-   Se pueden actualizar y eliminar datos.
-   Existen pruebas de permisos, aislamiento y recuperación.
-   MCP funciona con al menos un agente real.
-   Se puede instalar, configurar, respaldar y restaurar.
-   Los resultados de coste y latencia están documentados.
-   La comparación con la memoria anterior es reproducible.
