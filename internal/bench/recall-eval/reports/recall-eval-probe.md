# recall-eval Phase 2 C-hybrid ingest probe

- Generated: `2026-12-27T00:48:27Z`
- Branch: `erickdevup/audit-recall-eval`
- Engine commit: `7b554f330fdfc8af3fde4265be9d1e6760d8a1cf`
- Harness binary SHA-256: `aaf3427bb6d4b915cae75b98eea4742ee058ae16bd60e63c0c26cb3ff3e50074`
- System: `C` (hybrid granite fp32)
- Model: `ibm-granite/granite-embedding-97m-multilingual-r2` (dim 384, ONNX `onnx/model.onnx`, 390004608 bytes, sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`)
- Dataset: `huggingface/recall-eval` @ `d2ae06c020a1e5b2ee07534b4ddc4b15ca4838aa` (47 pinned files verified)
- Legend: protocol=`retrieval-only (adapted: message-level; declared sets funes-memory + sharegpt-en)`; embedder=ibm-granite/granite-embedding-97m-multilingual-r2 fp32 (onnx/model.onnx, dim 384, 390004608 bytes, sha256 68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70); C hybrid (granite fp32); tokens/query: Tokens returned per query estimated as chars/4 from the sum of returned top-8 message text runes (no JSON wrappers); reported mean / p50 / p95; shared bank: one local shared bank for all agents: no per-agent ACLs, keys or private scopes; isolation is enforced at bank level (separate/forbidden bank) and by record tags agent/session/project; every agent may read and write everything in the shared bank; this adaptation uses one fresh shared bank per set/repeat/probe with record tags session_id/message/set/harness (see mapping)
- Gates: leaks=n/a (single shared bank, no forbidden-bank cases in this adaptation; no per-agent ACLs/keys/private scopes; leaks=0 is not measured by a cross-bank test); abstention=n/a (all queries are ranked retrieval; there are no expect_empty/abstention cases in recall-eval); as_of=n/a (no temporal-validity/as_of cases in recall-eval; the adapter never passes as_of); lineage=n/a (no supersession chains or derived/superseded memories in recall-eval; every record is a plain kind=message memory)
- Set: `sharegpt-en` (sample 200 of 6738; completed 200: true)
- Sampling: deterministic uniform stride over the set's non-empty extracted messages in session-list/message-index order: index_i = floor(i*N/k), i=0..k-1
- Model load: 1.61 s; setup: 0.03 s
- Ingest: 581.05 s for 200 messages = **0.34 msg/s**
- Per-message latency: mean 2905.23 ms, p50 1874.00 ms, p95 8833.88 ms, worst 20595.94 ms (worst message 2043 chars, sample index 39)
- Projected full `sharegpt-en` ingest per repeat from observed rate: 19575.5 s = **326.26 min** (cap 45 min/repeat)
- Exceeds cap: **true**
- Projected `sharegpt-en` (6,738 messages) ingest per repeat: 19575.5 s = 326.26 min
- Projected `funes-memory` (38,703 messages) ingest per repeat: 112441.3 s = 1874.02 min
- Peak RSS: 1204.2 MiB; DB size: 5.52 MiB

## Notes

- Probe samples 200 messages of sharegpt-en with a fixed deterministic method: deterministic uniform stride over the set's non-empty extracted messages in session-list/message-index order: index_i = floor(i*N/k), i=0..k-1.
- Each sampled message is ingested through the exact adapter ingest path: one store.Remember per message on a fresh hybrid bank with granite fp32, per-record embedding; per-message latency is Remember wall time in ms (nearest-rank p50/p95).
- Projection = total non-empty messages of the set / observed msg/s (completed messages / ingest seconds); cap is 45 minutes per repeat per set (<=90 min/set for 2 repeats).
- Scratch SQLite DB uses the engine Open pragmas plus synchronous=OFF (scratch durability disabled; retrieval behavior unchanged).
- Measured on a shared host; CPU contention from other jobs affects msg/s.
- Host load average at probe time: 4.87 7.32 7.50 9/2094 474870.
