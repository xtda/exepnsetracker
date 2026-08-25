-- +goose Up
CREATE TABLE import_runs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    file_name TEXT NOT NULL,
    file_sha256 TEXT NOT NULL,
    source_kind TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('preview', 'committed', 'failed')),
    payload_json TEXT NOT NULL,
    summary_json TEXT NOT NULL,
    warnings_json TEXT NOT NULL,
    error_text TEXT,
    created_by_user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    committed_at TEXT
);

CREATE INDEX idx_import_runs_created ON import_runs(created_at DESC);
CREATE UNIQUE INDEX idx_import_runs_committed_file ON import_runs(file_sha256) WHERE status = 'committed';

CREATE TABLE import_entity_links (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    import_run_id INTEGER NOT NULL REFERENCES import_runs(id) ON DELETE CASCADE,
    entity_type TEXT NOT NULL,
    entity_id INTEGER NOT NULL,
    source_sheet TEXT NOT NULL,
    source_row INTEGER NOT NULL,
    source_key TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_import_entity_links_run ON import_entity_links(import_run_id, entity_type);

-- +goose Down
DROP TABLE IF EXISTS import_entity_links;
DROP TABLE IF EXISTS import_runs;
