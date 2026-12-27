# MemoryAgentBench LME(S*) audition report

- Generated: 2026-12-26T17:11:33Z
- Dataset: ai-hyz/MemoryAgentBench @ 7ea066982b140a19337e17e60d45d4076e042faf
- OpenLore: openlore dev (binary 6d297477c13eaed3c35bd2c7db7e80711a70835d6275687c7712e30ccc5730c5)
- Split: first 2 question groups + first 1 context sessions (distractors) per dialogue (0/0 = full); full dataset: 5 dialogues, 300 questions, 6440 turns
- Cost: US$0.00 (retrieval-only)
- Legend: retrieval-only adapted protocol (non-official); metrics deterministic; tokens/query estimated as chars/4; embeddings local granite fp32 (D2); shared-bank semantics: one local shared bank for all agents, no per-agent ACLs/keys/private scopes, isolation enforced at bank level only (separate/forbidden bank) and record tags (agent/session/project), every agent can read/write everything in the shared bank

## System: main-hybrid

- repeat 1: R@5 0.900 | R@10 0.950 | MRR 0.635 | n=10/300 (no-gold 10, outside-split 280) | turns=230 | ingest 0.141 t/s | p50 1176.2 ms | p95 2946.9 ms
- repeat 2: R@5 0.900 | R@10 0.950 | MRR 0.635 | n=10/300 (no-gold 10, outside-split 280) | turns=230 | ingest 0.159 t/s | p50 1467.4 ms | p95 5590.1 ms

## System: lexical-only

- repeat 1: R@5 0.700 | R@10 0.800 | MRR 0.592 | n=10/300 (no-gold 10, outside-split 280) | turns=230 | ingest 64.115 t/s | p50 64.9 ms | p95 322.9 ms
- repeat 2: R@5 0.700 | R@10 0.800 | MRR 0.592 | n=10/300 (no-gold 10, outside-split 280) | turns=230 | ingest 81.175 t/s | p50 77.9 ms | p95 117.2 ms

## System: broken

- repeat 1: R@5 0.000 | R@10 0.000 | MRR 0.000 | n=10/300 (no-gold 10, outside-split 280) | turns=230 | ingest 15.878 t/s | p50 1.3 ms | p95 4.4 ms
- repeat 2: R@5 0.000 | R@10 0.000 | MRR 0.000 | n=10/300 (no-gold 10, outside-split 280) | turns=230 | ingest 28.294 t/s | p50 0.2 ms | p95 100.8 ms

