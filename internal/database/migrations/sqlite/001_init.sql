CREATE TABLE settings (
    name  TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    username   TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);

CREATE TABLE folders (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    path        TEXT NOT NULL UNIQUE,
    enabled     INTEGER NOT NULL,
    output_mode TEXT NOT NULL,
    output_dir  TEXT NOT NULL,
    profile     TEXT NOT NULL,
    created_at  INTEGER NOT NULL
);

CREATE TABLE jobs (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    kind          TEXT NOT NULL,
    status        TEXT NOT NULL,
    priority      INTEGER NOT NULL,
    source_path   TEXT NOT NULL,
    output_path   TEXT NOT NULL,
    result_path   TEXT NOT NULL,
    output_mode   TEXT NOT NULL,
    folder_id     INTEGER,
    settings      TEXT NOT NULL,
    force_run     INTEGER NOT NULL,
    original_size INTEGER NOT NULL,
    output_size   INTEGER NOT NULL,
    progress      REAL NOT NULL,
    detail        TEXT NOT NULL,
    error         TEXT NOT NULL,
    command       TEXT NOT NULL,
    created_at    INTEGER NOT NULL,
    started_at    INTEGER NOT NULL,
    finished_at   INTEGER NOT NULL
);
CREATE INDEX jobs_queue ON jobs (status, priority, id);
CREATE INDEX jobs_finished ON jobs (finished_at);

-- What each watch folder has already dealt with, kept apart from history so that clearing
-- history never re-encodes anything.
CREATE TABLE seen (
    folder_id INTEGER NOT NULL,
    path_hash TEXT NOT NULL,
    path      TEXT NOT NULL,
    size      INTEGER NOT NULL,
    mtime     INTEGER NOT NULL,
    PRIMARY KEY (folder_id, path_hash)
);
