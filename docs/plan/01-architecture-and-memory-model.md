# Arquitectura y modelo de memoria

## 1. Vista general

El sistema se divide en cuatro capas:

1.  **Interfaces:** MCP, API, SDK y adaptadores.
2.  **Memory Core:** almacenamiento, búsqueda, estado, relaciones,
    permisos y procedencia.
3.  **Learning Engine:** extracción, consolidación, dreaming y
    propuestas de mejora.
4.  **Evaluation:** datasets, tareas, métricas, comparaciones y
    regresiones.

Los agentes y sus harnesses permanecen externos. El motor ofrece memoria
y aprendizaje; no ejecuta por defecto el trabajo principal del agente.

## 2. Modelo de tres niveles

### L0 --- Hot memory / estado activo

Información pequeña y de acceso frecuente:

-   Perfil y preferencias relevantes.
-   Objetivos activos.
-   Estado actual de un proyecto.
-   Restricciones vigentes.
-   Procedimientos aprobados de uso frecuente.

L0 debe ser rápido y compacto. No debe convertirse en una copia
arbitraria de toda la conversación.

### L1 --- Índices y conocimiento derivado

Contenido que ayuda a encontrar y utilizar información:

-   Índices lexicales y semánticos.
-   Resúmenes de episodios.
-   Decisiones estructuradas.
-   Entidades y relaciones.
-   Procedimientos candidatos o aprobados.
-   Referencias a los eventos originales.

Un resumen debe contener referencias a los eventos de origen, fecha de
generación, versión del extractor y nivel de confianza cuando
corresponda.

### L2 --- Registro original de eventos

Registro histórico de lo ocurrido:

-   Mensajes de usuario y agente.
-   Llamadas a herramientas y resultados.
-   Feedback explícito.
-   Acciones y resultados observables.
-   Cambios de estado.
-   Errores y correcciones.

El registro debe ser append-only en el sentido lógico: no reescribir
silenciosamente un evento histórico. La eliminación por privacidad o
políticas de retención sí debe ser posible y auditable; "inmutable" no
debe convertirse en excusa para conservar datos que deben borrarse.

## 3. No confundir KB con memoria

La Knowledge Base (KB) y la memoria se complementan, pero no son
equivalentes.

### KB --- conocimiento de dominio

Contiene información relativamente estable y validada:

-   Catálogo y atributos de productos.
-   Documentación.
-   Políticas del negocio.
-   FAQs.
-   Guías y material de referencia.

Debe tener fuente, versión y fecha de actualización. Para datos
transaccionales como precio, stock y estado de pedidos, consultar la
fuente autoritativa en tiempo real.

### Memoria --- experiencia y contexto

Contiene información contextual y temporal:

-   Qué preguntó una persona.
-   Qué recomendación recibió.
-   Qué aceptó o rechazó.
-   Qué decisión se tomó.
-   Qué intentos se hicieron.
-   Qué funcionó o falló.
-   Qué cambió y por qué.

La KB responde principalmente "¿qué sabemos del dominio?". La memoria
responde "¿qué ha ocurrido en este contexto y qué aprendimos de ello?".

## 4. Tipos de memoria previstos

-   **Episódica:** eventos y experiencias concretas.
-   **Semántica:** hechos y conocimiento contextual extraídos.
-   **De proyecto:** objetivos, decisiones, features, dependencias y
    estado.
-   **Procedimental:** métodos, instrucciones y estrategias
    reutilizables.
-   **Relacional:** vínculos entre entidades, personas, proyectos,
    decisiones y eventos.
-   **Compartida:** conocimiento publicado para otros agentes con
    permisos explícitos.

No es necesario implementar todos los tipos en V1. Son categorías para
orientar el modelo y evitar una arquitectura que solo entienda
conversaciones.

## 5. Estructuras mínimas orientativas

### events

-   id
-   tenant_id / namespace_id
-   agent_id
-   session_id
-   project_id (nullable)
-   event_type
-   actor
-   content
-   occurred_at
-   recorded_at
-   source
-   metadata_json
-   retention_policy

### memories

-   id
-   namespace_id
-   memory_type
-   content
-   status
-   valid_from / valid_until
-   confidence
-   created_at / updated_at
-   source_event_ids o tabla de procedencia
-   supersedes_memory_id (nullable)

### entities y relations

-   entities: id, namespace_id, type, canonical_name, metadata
-   relations: id, namespace_id, source_id, relation_type, target_id,
    evidence_event_id, created_at

### procedures

-   id
-   namespace_id
-   name
-   description
-   version
-   status: candidate / approved / rejected / deprecated
-   evidence_refs
-   evaluation_id
-   created_at

Los esquemas exactos deben definirse a partir de los casos de uso y no
implementarse todos de golpe.

## 6. Recuperación

La recuperación debe ser escalonada:

1.  Identificar namespace, agente, usuario y proyecto autorizados.
2.  Consultar L0 para contexto activo relevante.
3.  Buscar en L1 mediante FTS5/BM25 y, cuando aporte valor, búsqueda
    vectorial.
4.  Fusionar resultados lexicales y semánticos; evaluar RRF frente a
    alternativas.
5.  Leer eventos originales de L2 para verificar detalles, comandos,
    citas o secuencias.
6.  Devolver contenido con referencias, fecha y procedencia.

No ejecutar SQL arbitrario proporcionado por un modelo sobre la base
principal. Si se ofrece una herramienta SQL, debe ser de solo lectura,
con tablas/vistas permitidas, límites de filas, timeout, namespace
forzado y consultas preparadas o validadas. Preferir herramientas de
búsqueda específicas para V1.

## 7. Aprendizaje y Dreaming

Dreaming es un proceso de fondo, no un agente que debe ejecutarse
después de cada mensaje.

Workflow orientativo:

1.  Detectar nuevos eventos o un umbral de actividad.
2.  Seleccionar episodios relevantes.
3.  Extraer hechos, decisiones, resultados y posibles aprendizajes.
4.  Comparar con el conocimiento vigente.
5.  Detectar contradicciones y duplicados.
6.  Crear o actualizar recuerdos derivados con procedencia.
7.  Proponer procedimientos o hipótesis.
8.  Enviar cambios de comportamiento a evaluación antes de aprobarlos.

El workflow debe ser persistente, idempotente, observable y capaz de
reintentar. En V1 puede implementarse con Go y estados persistidos en
SQLite; no hace falta LangGraph ni un sistema distribuido.

## 8. Integración con harnesses

-   MCP permite al agente llamar explícitamente a herramientas de
    memoria.
-   SDK/API permite que una aplicación controle el momento y la forma de
    guardar y recuperar.
-   Middleware/adapters pueden capturar automáticamente eventos de
    ejecución.
-   Integraciones profundas permiten observar resultados, contexto y
    feedback con mayor fiabilidad.

MCP no garantiza que el agente invoque herramientas ni observa eventos
que ocurren fuera de ellas. Por tanto, la integración debe tener
niveles, sin exigir controlar todos los harnesses.

## 9. Seguridad y privacidad

-   Aislamiento por tenant, usuario, proyecto y agente.
-   Permisos de lectura/escritura/compartición.
-   Procedencia y auditoría de acceso.
-   Retención configurable y eliminación real.
-   Minimización de datos y redacción de secretos.
-   No usar memoria privada de un agente como memoria compartida
    automáticamente.
-   Evitar guardar credenciales, tokens o información sensible
    innecesaria.
