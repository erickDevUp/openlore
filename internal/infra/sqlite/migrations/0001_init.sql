-- 0001_init.sql — OpenLore V1 schema.

CREATE TABLE banks (
    id TEXT NOT NULL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    config_json TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL
);

CREATE TABLE record_tags (
    bank_id TEXT NOT NULL REFERENCES banks(id),
    record_type TEXT NOT NULL CHECK (record_type IN ('event', 'memory', 'document')),
    record_id TEXT NOT NULL,
    key TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (record_type, record_id, key)
);

CREATE INDEX idx_record_tags_bank_key_value ON record_tags (bank_id, key, value);

CREATE TABLE events (
    id TEXT NOT NULL PRIMARY KEY,
    bank_id TEXT NOT NULL REFERENCES banks(id),
    event_type TEXT NOT NULL,
    actor TEXT,
    content TEXT NOT NULL,
    occurred_at TEXT NOT NULL,
    recorded_at TEXT NOT NULL,
    source TEXT,
    metadata_json TEXT,
    retention_until TEXT
);

CREATE TABLE memories (
    id TEXT NOT NULL PRIMARY KEY,
    bank_id TEXT NOT NULL REFERENCES banks(id),
    kind TEXT,
    content TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'superseded', 'retracted', 'expired')),
    confidence REAL,
    valid_from TEXT,
    valid_until TEXT,
    supersedes_id TEXT REFERENCES memories(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    metadata_json TEXT
);

CREATE TABLE memory_sources (
    memory_id TEXT NOT NULL REFERENCES memories(id) ON DELETE CASCADE,
    event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('evidence', 'contradicts')),
    quote TEXT,
    PRIMARY KEY (memory_id, event_id)
);

CREATE TABLE kb_documents (
    id TEXT NOT NULL PRIMARY KEY,
    bank_id TEXT NOT NULL REFERENCES banks(id),
    source TEXT NOT NULL,
    title TEXT,
    sha256 TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'active',
    content TEXT NOT NULL,
    metadata_json TEXT,
    UNIQUE (bank_id, source)
);

CREATE TABLE kb_chunks (
    id TEXT NOT NULL PRIMARY KEY,
    document_id TEXT NOT NULL REFERENCES kb_documents(id) ON DELETE CASCADE,
    bank_id TEXT NOT NULL REFERENCES banks(id),
    ordinal INTEGER NOT NULL,
    heading_path TEXT,
    text TEXT NOT NULL,
    n_tokens INTEGER,
    metadata_json TEXT,
    UNIQUE (document_id, ordinal)
);

CREATE TABLE embeddings (
    owner_type TEXT NOT NULL CHECK (owner_type IN ('kb_chunk', 'memory')),
    owner_id TEXT NOT NULL,
    bank_id TEXT NOT NULL REFERENCES banks(id),
    model TEXT NOT NULL,
    dim INTEGER NOT NULL,
    vector BLOB NOT NULL,
    PRIMARY KEY (owner_type, owner_id, model)
);

-- FTS5 virtual tables (external content, synced by triggers).
CREATE VIRTUAL TABLE events_fts USING fts5(
    content,
    content = 'events',
    content_rowid = 'rowid',
    tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER events_fts_ai AFTER INSERT ON events BEGIN
    INSERT INTO events_fts (rowid, content) VALUES (new.rowid, new.content);
END;

CREATE TRIGGER events_fts_ad AFTER DELETE ON events BEGIN
    INSERT INTO events_fts (events_fts, rowid, content) VALUES ('delete', old.rowid, old.content);
END;

CREATE TRIGGER events_fts_au AFTER UPDATE OF content ON events BEGIN
    INSERT INTO events_fts (events_fts, rowid, content) VALUES ('delete', old.rowid, old.content);
    INSERT INTO events_fts (rowid, content) VALUES (new.rowid, new.content);
END;

CREATE VIRTUAL TABLE memories_fts USING fts5(
    content,
    content = 'memories',
    content_rowid = 'rowid',
    tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER memories_fts_ai AFTER INSERT ON memories BEGIN
    INSERT INTO memories_fts (rowid, content) VALUES (new.rowid, new.content);
END;

CREATE TRIGGER memories_fts_ad AFTER DELETE ON memories BEGIN
    INSERT INTO memories_fts (memories_fts, rowid, content) VALUES ('delete', old.rowid, old.content);
END;

CREATE TRIGGER memories_fts_au AFTER UPDATE OF content ON memories BEGIN
    INSERT INTO memories_fts (memories_fts, rowid, content) VALUES ('delete', old.rowid, old.content);
    INSERT INTO memories_fts (rowid, content) VALUES (new.rowid, new.content);
END;

CREATE VIRTUAL TABLE kb_chunks_fts USING fts5(
    text,
    content = 'kb_chunks',
    content_rowid = 'rowid',
    tokenize = 'unicode61 remove_diacritics 2'
);

CREATE TRIGGER kb_chunks_fts_ai AFTER INSERT ON kb_chunks BEGIN
    INSERT INTO kb_chunks_fts (rowid, text) VALUES (new.rowid, new.text);
END;

CREATE TRIGGER kb_chunks_fts_ad AFTER DELETE ON kb_chunks BEGIN
    INSERT INTO kb_chunks_fts (kb_chunks_fts, rowid, text) VALUES ('delete', old.rowid, old.text);
END;

CREATE TRIGGER kb_chunks_fts_au AFTER UPDATE OF text ON kb_chunks BEGIN
    INSERT INTO kb_chunks_fts (kb_chunks_fts, rowid, text) VALUES ('delete', old.rowid, old.text);
    INSERT INTO kb_chunks_fts (rowid, text) VALUES (new.rowid, new.text);
END;
