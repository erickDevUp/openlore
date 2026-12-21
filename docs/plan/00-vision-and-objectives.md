# Memory Engine --- visión y objetivos

## 1. Propósito general

Construir una infraestructura abierta, local-first y portable de
**memoria y aprendizaje para agentes de IA**. Su función no es ser otro
framework de agentes ni limitarse a guardar conversaciones: debe ayudar
a que distintos agentes conserven contexto, recuperen experiencias,
mantengan conocimiento actualizado y mejoren sus procedimientos mediante
evidencia.

La propuesta central:

> Una infraestructura que permite a los agentes recordar lo que ocurrió,
> entender qué sigue siendo válido, aprender de sus experiencias y
> reutilizar mejoras verificadas, sin depender de un único harness o
> framework.

El motor debe poder utilizarse con agentes personales, agentes de
negocio, sistemas de soporte, agentes de e-commerce y agentes que
gestionan proyectos de software.

## 2. Objetivos técnicos

### 2.1 Memoria fiable

-   Conservar los eventos originales: mensajes, llamadas a herramientas,
    resultados, feedback y cambios relevantes.
-   No destruir la fuente original al generar resúmenes o recuerdos
    derivados.
-   Permitir recuperación lexical, semántica y estructurada.
-   Mantener procedencia: cada recuerdo derivado debe poder enlazarse
    con los eventos que lo justifican.
-   Gestionar actualizaciones, contradicciones, caducidad, eliminación y
    permisos.
-   Aislar datos por usuario, organización, proyecto y agente.

### 2.2 Conocimiento útil y actualizado

Separar tres responsabilidades:

-   **Historial:** qué ocurrió y cuándo.
-   **Conocimiento derivado:** qué hechos, decisiones, relaciones o
    procedimientos se han inferido de los eventos.
-   **Estado actual:** qué se considera vigente en este momento.

Un historial puede conservar una política antigua; el estado actual debe
señalar cuál está vigente y por qué. Las actualizaciones no deben borrar
silenciosamente la historia.

### 2.3 Aprendizaje

El motor debe evolucionar gradualmente desde recordar hasta ayudar a
mejorar:

1.  Registrar experiencias.
2.  Recuperar experiencias relevantes.
3.  Extraer aprendizajes y procedimientos candidatos.
4.  Detectar patrones y contradicciones.
5.  Evaluar hipótesis de mejora.
6.  Publicar procedimientos o estrategias versionadas si superan
    criterios definidos.
7.  Observar resultados posteriores y revertir cambios si producen
    regresiones.

No se debe prometer self-improvement general. El objetivo es crear
infraestructura para aprendizaje controlado, medible y reversible.

### 2.4 Interoperabilidad

-   API y SDK para integración directa.
-   MCP como interfaz universal para agentes compatibles.
-   Adaptadores opcionales para harnesses y frameworks concretos.
-   El motor no debe necesitar controlar el harness para funcionar.
-   Las integraciones más profundas permitirán capturar automáticamente
    ejecuciones, resultados y feedback que MCP por sí solo no observa.

### 2.5 Local-first y portabilidad

-   Core en Go.
-   SQLite como primera base de datos.
-   FTS5/BM25 para recuperación lexical.
-   sqlite-vec como capacidad semántica opcional, después de validar su
    integración y rendimiento.
-   Binario instalable y configuración sencilla.
-   Posibilidad de desplegar el mismo motor en un VPS.
-   No introducir infraestructura distribuida antes de necesitarla.

## 3. Objetivos personales y profesionales

El proyecto también tiene objetivos personales legítimos, pero conviene
no confundirlos con los criterios técnicos de éxito.

### Aprendizaje

-   Profundizar en Go, bases de datos, retrieval, sistemas asíncronos,
    MCP, evaluación de LLM y arquitectura de agentes.
-   Aprender a diseñar sistemas que preserven datos, manejen fallos y
    puedan evolucionar sin romper integraciones.
-   Investigar de forma práctica qué aporta la memoria frente a context
    windows más grandes o búsquedas sobre historiales originales.

### Portfolio y reputación técnica

-   Publicar un proyecto open source técnicamente serio.
-   Documentar decisiones y trade-offs.
-   Publicar benchmarks reproducibles, incluyendo resultados negativos.
-   Mostrar una demo que explique capacidades reales y limitaciones.
-   Conseguir integraciones y usuarios externos; no medir el éxito solo
    por estrellas de GitHub.

### Dirección profesional

El proyecto debe demostrar capacidades de AI Engineering y Product
Engineering: diseño de sistemas, evaluación, fiabilidad, recuperación,
integración con agentes y comprensión de problemas reales.

### Motivación personal

La memoria y el aprendizaje de agentes son el área de exploración
principal. El proyecto debe mantener espacio para investigación y
experimentación sin convertir cada hipótesis en una funcionalidad
obligatoria de producción.

## 4. Qué no es el proyecto

-   No es un framework general de agentes.
-   No es un harness que reemplace Claude Code, Codex, OpenCode u otros
    runtimes.
-   No es únicamente una base vectorial o un almacén de embeddings.
-   No es exclusivamente una memoria para coding agents.
-   No es una promesa de inteligencia autónoma o self-improvement
    general.
-   La aldea de agentes no es el producto central: es un laboratorio y
    una demostración.

## 5. Principios de diseño

1.  **Preservar antes de resumir:** mantener los eventos originales
    siempre que sea legal y apropiado.
2.  **Los resúmenes son índices, no sustitutos:** los recuerdos
    derivados enlazan con su evidencia.
3.  **Separar historia y estado:** recordar algo que fue cierto no
    significa que siga siendo cierto.
4.  **Recuperar bajo demanda:** no inyectar todo el historial en cada
    prompt.
5.  **Aprender con evidencia:** un patrón observado no se convierte
    automáticamente en una regla.
6.  **Cambios reversibles:** procedimientos e instrucciones aprendidas
    deben tener versión, evaluación y rollback.
7.  **Privacidad por diseño:** aislamiento, permisos, retención y
    eliminación explícitos.
8.  **Integración gradual:** MCP primero; adaptadores más profundos
    cuando exista una necesidad demostrada.

## 6. Indicadores de éxito a largo plazo

-   Calidad de recuperación en datasets reproducibles.
-   Menos errores repetidos en tareas comparables.
-   Mejora demostrable al aplicar procedimientos aprendidos.
-   Coste y latencia por consulta y por tarea.
-   Capacidad de reconstruir la procedencia de un recuerdo.
-   Integraciones externas y uso real.
-   Instalaciones, issues útiles, contribuciones y adopción.
-   Facilidad de instalación y operación local.

Las estrellas y las publicaciones ayudan a la visibilidad, pero no
sustituyen estas métricas.
