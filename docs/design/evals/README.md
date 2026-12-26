# Evals V1 — retrieval-only

**Gate de creación de evals:** toda decisión de creación de eval (nueva suite, caso, grader, regla de decisión o adopción de benchmark) pasa por Missy | AI Evals antes de implementarse o aceptarse.

Contrato de evaluación y tabla canónica: [`contract.md`](contract.md) · [`canonical-table.md`](canonical-table.md) (documentos en inglés; este README sigue en español).

- `evals.excalidraw` / `evals.png` — diagrama del flujo de evaluación.
- `evals-overview.html` — resumen visual (se abre en cualquier navegador).

Sistemas comparados: A (sin memoria), B (solo FTS5), C (híbrido FTS5 + modelo de embeddings registrado, default granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2`; `intfloat/multilingual-e5-small` sigue seleccionable con `-model`; el baseline histórico v1.1 usó e5) + RRF.
Métricas: Recall@1/3/10, MRR, nDCG@10, fugas entre banks (0), latencia p50/p95, tamaño de contexto entregado (top-10, estimado chars/4; no es el cap del bank).
Dataset actual v1.1: 70 casos (50 propios + 20 adaptados de Beauty, 4 out-of-corpus) con pools expandidos; v1 queda como archivo histórico. Sin juez LLM en V1.

Idiomas: casos en español e inglés (mínimo) + cross-lingual (pregunta en un idioma, evidencia en otro).
El reporte separa métricas por idioma, categoría, language x category y cross-lingual (y cross-lingual por categoría); cada caso tiene `lang` (y `query_lang`/`evidence_lang` opcionales). Baseline real y caveats completos en `internal/evals/README.md` y `internal/evals/reports/v1.1-baseline.{json,md}`.
