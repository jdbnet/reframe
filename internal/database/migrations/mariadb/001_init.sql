CREATE TABLE settings (
    name  VARCHAR(100) PRIMARY KEY,
    value TEXT NOT NULL
) CHARACTER SET utf8mb4;

CREATE TABLE sessions (
    token_hash CHAR(64) PRIMARY KEY,
    username   VARCHAR(255) NOT NULL,
    expires_at BIGINT NOT NULL
) CHARACTER SET utf8mb4;

CREATE TABLE folders (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    path        VARCHAR(700) NOT NULL UNIQUE,
    enabled     TINYINT(1) NOT NULL,
    output_mode VARCHAR(20) NOT NULL,
    output_dir  TEXT NOT NULL,
    profile     TEXT NOT NULL,
    created_at  BIGINT NOT NULL
) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;

CREATE TABLE jobs (
    id            BIGINT AUTO_INCREMENT PRIMARY KEY,
    kind          VARCHAR(10) NOT NULL,
    status        VARCHAR(20) NOT NULL,
    priority      BIGINT NOT NULL,
    source_path   TEXT NOT NULL,
    output_path   TEXT NOT NULL,
    result_path   TEXT NOT NULL,
    output_mode   VARCHAR(20) NOT NULL,
    folder_id     BIGINT,
    settings      TEXT NOT NULL,
    force_run     TINYINT(1) NOT NULL,
    original_size BIGINT NOT NULL,
    output_size   BIGINT NOT NULL,
    progress      DOUBLE NOT NULL,
    detail        TEXT NOT NULL,
    error         TEXT NOT NULL,
    command       TEXT NOT NULL,
    created_at    BIGINT NOT NULL,
    started_at    BIGINT NOT NULL,
    finished_at   BIGINT NOT NULL,
    INDEX jobs_queue (status, priority, id),
    INDEX jobs_finished (finished_at)
) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;

-- What each watch folder has already dealt with, kept apart from history so that clearing
-- history never re-encodes anything.
CREATE TABLE seen (
    folder_id BIGINT NOT NULL,
    path_hash CHAR(64) NOT NULL,
    path      TEXT NOT NULL,
    size      BIGINT NOT NULL,
    mtime     BIGINT NOT NULL,
    PRIMARY KEY (folder_id, path_hash)
) CHARACTER SET utf8mb4;
