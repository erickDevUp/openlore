# Evals V1 — retrieval-only

- `evals.excalidraw` / `evals.png` — diagrama del flujo de evaluación.
- `evals-overview.html` — resumen visual (se abre en cualquier navegador).

Sistemas comparados: A (sin memoria), B (solo FTS5), C (híbrido FTS5 + `multilingual-e5-small` + RRF).
Métricas: Recall@10, MRR, nDCG@10, fugas entre banks (0), latencia p50/p95, tamaño de contexto.
Dataset inicial: ~50 casos sintéticos + ~20 de Beauty adaptados. Sin juez LLM en V1.

Idiomas: casos en español e inglés (mínimo) + cross-lingual (pregunta en un idioma, evidencia en otro).
El reporte separa métricas por idioma y categoría; cada caso tiene `lang` (y `query_lang`/`evidence_lang` opcionales).
