#!/usr/bin/env python3
"""Extract recall-eval parquet traces into a normalized JSONL message cache.

This is a dataset preparation step (it needs pyarrow to read the pinned
parquet files); the Go adapter and runner read only the resulting JSONL with
the Go standard library.

Usage:
  python extract_parquet.py --dataset-dir <repo> --parquet-dir <cache/parquet> \
      --out-dir <cache/extracted> [--sets set ...]

Output: one JSONL line per non-empty message:
  {"session_id": "...", "harness": "...", "message": <0-based index>, "text": "..."}

The message text is baseline.py's `text_of(message)` verbatim: reasoning_content,
content, and tool_calls name/arguments joined by "\n". Empty texts are skipped
while preserving the original message index, exactly like baseline.py.
"""
import argparse
import collections
import json
import os

SETS = [
    "funes-memory",
    "sharegpt-en",
    "sharegpt-zh",
    "swe-chat-zh",
    "swe-chat-pt",
    "thomasmustier-pi-sessions",
]

QUESTIONS = {
    "funes-memory": "funes-memory/questions.jsonl",
    "sharegpt-en": "sharegpt/questions-en.jsonl",
    "sharegpt-zh": "sharegpt/questions-zh.jsonl",
    "swe-chat-zh": "swe-chat/questions-zh.jsonl",
    "swe-chat-pt": "swe-chat/questions-pt.jsonl",
    "thomasmustier-pi-sessions": "thomasmustier-pi-sessions/questions.jsonl",
}

SESSIONS = {
    "funes-memory": "funes-memory/sessions.jsonl",
    "sharegpt-en": "sharegpt/sessions-en.jsonl",
    "sharegpt-zh": "sharegpt/sessions-zh.jsonl",
    "swe-chat-zh": "swe-chat/sessions-zh.jsonl",
    "swe-chat-pt": "swe-chat/sessions-pt.jsonl",
    "thomasmustier-pi-sessions": "thomasmustier-pi-sessions/sessions.jsonl",
}


def text_of(message):
    """What a message says: its reasoning, its text and its tool calls."""
    parts = [message.get("reasoning_content"), message.get("content")]
    for call in message.get("tool_calls") or []:
        function = call.get("function") or {}
        parts += [function.get("name"), function.get("arguments")]
    return "\n".join(p if isinstance(p, str) else json.dumps(p, ensure_ascii=False) for p in parts if p)


def read_jsonl(path):
    with open(path, encoding="utf-8") as f:
        return [json.loads(line) for line in f if line.strip()]


def parquet_path(parquet_dir, repo, path):
    return os.path.join(parquet_dir, repo.replace("/", "__"), path.replace("/", os.sep))


def extract_set(name, dataset_dir, parquet_dir, out_dir):
    import pyarrow.parquet as pq

    listed = read_jsonl(os.path.join(dataset_dir, SESSIONS[name]))
    files = collections.defaultdict(list)
    for e in listed:
        files[(e["repo"], e["revision"], e["path"])].append(e["session_id"])

    found = {}
    for (repo, revision, path), ids in sorted(files.items()):
        local = parquet_path(parquet_dir, repo, path)
        if not os.path.exists(local):
            raise SystemExit(f"{name}: missing parquet file {local} for {repo}@{revision}")
        pf = pq.ParquetFile(local)
        names = pf.schema_arrow.names
        cols = ["session_id", "messages"] + (["harness"] if "harness" in names else [])
        wanted = set(ids)
        found_here = {}
        # Iterate in small batches to bound peak memory on large converted parquet files.
        for batch in pf.iter_batches(batch_size=8, columns=cols):
            sids = batch.column("session_id").to_pylist()
            if not any(sid in wanted for sid in sids):
                continue
            harnesses = batch.column("harness").to_pylist() if "harness" in cols else [None] * len(sids)
            messages_col = batch.column("messages").to_pylist()
            for sid, harness, raw_messages in zip(sids, harnesses, messages_col):
                if sid not in wanted or sid in found_here:
                    continue
                if not harness:
                    harness = "pi" if repo.startswith("thomasmustier/") else "unknown"
                found_here[sid] = (harness, raw_messages)
        if sorted(found_here.keys()) != sorted(ids):
            raise SystemExit(
                f"{name}: {repo}/{path} holds {len(found_here)} of the {len(ids)} sessions listed, once each"
            )
        found.update(found_here)

    os.makedirs(out_dir, exist_ok=True)
    out_path = os.path.join(out_dir, name + ".jsonl")
    harness_counts = collections.Counter()
    total = 0
    indexed = 0
    with open(out_path, "w", encoding="utf-8") as out:
        for e in listed:
            sid = e["session_id"]
            if sid not in found:
                raise SystemExit(f"{name}: listed session {sid} not found in parquet")
            harness, raw_messages = found[sid]
            messages = [json.loads(m) if isinstance(m, str) else m for m in raw_messages]
            total += len(messages)
            for i, message in enumerate(messages):
                text = text_of(message)
                if not text:
                    continue
                indexed += 1
                harness_counts[harness] += 1
                out.write(
                    json.dumps(
                        {"session_id": sid, "harness": harness, "message": i, "text": text},
                        ensure_ascii=False,
                    )
                    + "\n"
                )
    print(
        f"{name}: sessions={len(listed)} total_messages={total} indexed_messages={indexed} "
        f"harnesses={dict(sorted(harness_counts.items()))}"
    )


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--dataset-dir", required=True)
    ap.add_argument("--parquet-dir", required=True)
    ap.add_argument("--out-dir", required=True)
    ap.add_argument("--sets", nargs="+", choices=SETS, default=SETS)
    a = ap.parse_args()
    for name in a.sets:
        extract_set(name, a.dataset_dir, a.parquet_dir, a.out_dir)


if __name__ == "__main__":
    main()
