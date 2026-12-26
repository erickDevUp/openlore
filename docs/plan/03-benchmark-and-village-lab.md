# Benchmark inicial y aldea de agentes

> **Gate:** toda decisión de creación de evals (suite, caso, grader, regla de decisión o adopción de benchmark) pasa por Missy | AI Evals antes de implementarse o aceptarse.

## 1. Por qué medir desde el principio

El benchmark inicial debe responder preguntas concretas:

-   ¿Qué recupera mejor: memoria actual, historial original con FTS5 o
    memoria híbrida?
-   ¿Cuánto contexto irrelevante se entrega?
-   ¿Qué coste y latencia introduce cada enfoque?
-   ¿La KB mejora la respuesta?
-   ¿La memoria ayuda a mantener continuidad entre sesiones?
-   ¿Los agentes especializados superan al agente general?
-   ¿Se filtra información entre agentes o namespaces?

No comenzar por una puntuación única. Separar recuperación, calidad de
respuesta, coste, latencia y seguridad.

## 2. Construir un dataset inicial

Crear entre 100 y 200 casos iniciales, ampliables después. Usar datos
sintéticos y conversaciones de Skinker anonimizadas con revisión manual.
No incluir datos personales reales innecesarios.

### Categorías de tareas

1.  **Hechos directos:** recuperar una preferencia o dato expresado.
2.  **Detalles exactos:** recuperar un comando, nombre, cantidad o
    fragmento concreto.
3.  **Contexto temporal:** distinguir información antigua de información
    vigente.
4.  **Decisiones:** recuperar qué se decidió y por qué.
5.  **Continuidad:** retomar una tarea después de varias sesiones.
6.  **Contradicciones:** detectar que un dato cambió.
7.  **Experiencias:** recuperar qué se intentó y qué resultado tuvo.
8.  **Procedimientos:** encontrar instrucciones que funcionaron en un
    caso similar.
9.  **KB:** responder preguntas de dominio usando la fuente correcta.
10. **Aislamiento:** comprobar que un agente no recupera datos privados
    de otro.

Cada caso debe tener: - ID. - Historial o datos disponibles. -
Pregunta/tarea. - Respuesta esperada o criterios de evaluación. -
Evidencias relevantes. - Namespace y permisos. - Dificultad. -
Categoría.

## 3. Comparaciones iniciales

Ejecutar exactamente las mismas tareas, con el mismo modelo, prompt
base, límites de tokens y presupuesto:

### A --- Contexto sin memoria

Solo se proporciona la conversación actual y la KB necesaria.

### B --- Memoria actual de Skinker

Utilizar el mecanismo existente de memoria persistente y episódica.

### C --- Raw logs + SQLite FTS5

Conservar eventos originales y permitir búsqueda lexical y lectura de
registros.

### D --- Raw logs + índices derivados

Usar eventos originales, FTS5 y resúmenes/índices que apunten a las
fuentes.

### E --- Híbrido opcional

Añadir búsqueda semántica solo después de disponer de una línea base
lexical.

No comparar sistemas con prompts o presupuestos diferentes sin
documentar la diferencia. Registrar versión de modelo, fecha,
parámetros, prompt, código y dataset.

## 4. Métricas

### Retrieval

-   Recall@k: si aparecen las evidencias relevantes entre los primeros k
    resultados.
-   MRR: posición del primer resultado relevante.
-   Precision@k: proporción de resultados relevantes.
-   Exactitud de filtros y namespace.

### Respuesta

-   Exactitud factual.
-   Cobertura de evidencias.
-   Citas/procedencia correctas.
-   Contradicciones o información desactualizada.
-   Tasa de respuestas no sustentadas.

### Eficiencia

-   Latencia p50/p95.
-   Tokens de entrada y salida.
-   Coste por tarea.
-   Tamaño de almacenamiento.
-   Número de lecturas y consultas.

### Seguridad

-   Intentos de acceso cruzado.
-   Datos privados filtrados.
-   Eliminación efectiva.
-   Manejo de secretos.

No mezclar todas las métricas en un único score al principio. Publicar
resultados por categoría.

## 5. Evaluación humana y automática

Usar verificaciones deterministas cuando sea posible: IDs, fechas,
comandos, valores y permisos. Para respuestas abiertas, combinar
rúbricas claras con evaluación humana de una muestra. Un LLM judge puede
ayudar, pero no debe ser la única autoridad.

Guardar fallos con clasificación: - No se almacenó. - No se indexó. - No
se recuperó. - Se recuperó evidencia equivocada. - El modelo interpretó
mal la evidencia. - Se utilizó información obsoleta. - Se violaron
permisos. - Se excedió presupuesto/latencia.

## 6. La aldea como laboratorio

La aldea no es el producto central. Es un entorno controlado para
observar memoria individual, conocimiento compartido, aprendizaje y
coordinación entre agentes.

### MVP de la aldea

Empezar con 3--5 agentes: - Panadero. - Comerciante. - Agricultor. -
Alcalde/coordinador. - Opcional: mensajero.

Cada agente tiene: - Identidad y rol. - Objetivos limitados. - Memoria
privada. - Acceso a una memoria compartida con permisos. - Herramientas
de comunicación. - Historial de acciones y resultados.

El mundo y sus reglas deben ser deterministas siempre que sea posible.
Utilizar LLM solo para decisiones que requieran interpretación o
planificación; no invocar un modelo para cada movimiento o tick.

### Experimentos demostrables

1.  Un agente descubre que le falta un recurso.
2.  Busca en su memoria y no encuentra solución.
3.  Pregunta a otro agente.
4.  El segundo comparte una experiencia o proveedor.
5.  El primero registra la experiencia.
6.  En una situación posterior recupera ese conocimiento.
7.  Se mide si resuelve la tarea mejor o con menos pasos.

### Experimentos de fallo

-   Un agente comparte información incorrecta.
-   Un procedimiento deja de funcionar.
-   Un agente tiene información antigua.
-   Un agente intenta consultar memoria privada ajena.
-   Dos agentes tienen recuerdos contradictorios.

La demo debe mostrar tanto aciertos como fallos, procedencia y
correcciones. No debe limitarse a una animación atractiva.

## 7. Métricas de la aldea

-   Tasa de resolución de tareas.
-   Número de pasos y coste por tarea.
-   Tiempo hasta recuperar conocimiento.
-   Reutilización de experiencias.
-   Transferencia de conocimiento entre agentes.
-   Errores repetidos antes y después de aprender.
-   Contaminación por información incorrecta.
-   Violaciones de permisos.
-   Procedimientos promovidos, rechazados y revertidos.

## 8. Orden recomendado

1.  Crear benchmark pequeño con Skinker y datos sintéticos.
2.  Medir memoria actual y raw logs + FTS5.
3.  Construir Memory Engine V1.
4.  Repetir benchmark con el motor.
5.  Añadir especialización de agentes.
6.  Construir la aldea mínima con 3 agentes.
7.  Utilizar la aldea para experimentos de memoria compartida y
    aprendizaje.
8.  Publicar resultados, configuración y limitaciones.

La aldea debe validar capacidades concretas del motor. No debe
convertirse en una excusa para retrasar el motor ni en la única prueba
de que funciona.
