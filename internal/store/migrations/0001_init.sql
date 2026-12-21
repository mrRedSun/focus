CREATE TABLE people (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE,
    created_at INTEGER NOT NULL
);

CREATE TABLE devices (
    id         INTEGER PRIMARY KEY,
    kind       TEXT    NOT NULL CHECK (kind IN ('wifi', 'wireguard')),
    ident      TEXT    NOT NULL,
    label      TEXT    NOT NULL DEFAULT '',
    hostname   TEXT    NOT NULL DEFAULT '',
    person_id  INTEGER REFERENCES people (id) ON DELETE SET NULL,
    last_ip    TEXT    NOT NULL DEFAULT '',
    first_seen INTEGER NOT NULL,
    last_seen  INTEGER NOT NULL,
    claimed_by TEXT    NOT NULL DEFAULT '',
    UNIQUE (kind, ident)
);
CREATE INDEX devices_person ON devices (person_id);

CREATE TABLE groups (
    id                       INTEGER PRIMARY KEY,
    name                     TEXT    NOT NULL UNIQUE,
    active_bytes_per_min     INTEGER NOT NULL,
    audio_max_bytes_per_min  INTEGER NOT NULL,
    exempt_marker_window_min INTEGER NOT NULL,
    foreground_window_min    INTEGER NOT NULL,
    gap_bridge_min           INTEGER NOT NULL,
    quota_model              TEXT    NOT NULL CHECK (quota_model IN ('daily', 'rolling')),
    limit_min                INTEGER NOT NULL,
    reset_at_min             INTEGER NOT NULL DEFAULT 240,
    window_min               INTEGER NOT NULL DEFAULT 0,
    block_min                INTEGER NOT NULL DEFAULT 0,
    updated_at               INTEGER NOT NULL
);

CREATE TABLE group_domains (
    group_id INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    suffix   TEXT    NOT NULL UNIQUE,
    class    TEXT    NOT NULL CHECK (class IN ('strong', 'shared', 'exempt_marker')),
    PRIMARY KEY (group_id, suffix)
);

-- Raw per-minute data, kept 30 days. active/exempt are derived.
CREATE TABLE usage_minutes (
    device_id       INTEGER NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    group_id        INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    minute          INTEGER NOT NULL,
    bytes           INTEGER NOT NULL DEFAULT 0,
    ambiguous_bytes INTEGER NOT NULL DEFAULT 0,
    ambiguous_addrs INTEGER NOT NULL DEFAULT 0,
    shared_lookup   INTEGER NOT NULL DEFAULT 0,
    marker_lookup   INTEGER NOT NULL DEFAULT 0,
    active          INTEGER NOT NULL DEFAULT 0,
    exempt          INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (device_id, group_id, minute)
) WITHOUT ROWID;
CREATE INDEX usage_minutes_minute ON usage_minutes (minute);

-- Charged minutes, kept 1 year.
CREATE TABLE charged_minutes (
    person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    group_id  INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    minute    INTEGER NOT NULL,
    PRIMARY KEY (person_id, group_id, minute)
) WITHOUT ROWID;
CREATE INDEX charged_minutes_minute ON charged_minutes (minute);

-- Blocks the policy would have started (shadow mode), kept 1 year.
CREATE TABLE would_be_blocks (
    id         INTEGER PRIMARY KEY,
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    group_id   INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    start_min  INTEGER NOT NULL,
    end_min    INTEGER NOT NULL,
    used_min   INTEGER NOT NULL,
    limit_min  INTEGER NOT NULL,
    model      TEXT    NOT NULL,
    UNIQUE (person_id, group_id, start_min)
);
CREATE INDEX would_be_blocks_start ON would_be_blocks (start_min);

CREATE TABLE collector_status (
    id               INTEGER PRIMARY KEY CHECK (id = 1),
    last_poll_at     INTEGER NOT NULL DEFAULT 0,
    last_success_at  INTEGER NOT NULL DEFAULT 0,
    last_error       TEXT    NOT NULL DEFAULT '',
    last_duration_ms INTEGER NOT NULL DEFAULT 0,
    router_now       INTEGER NOT NULL DEFAULT 0,
    flows            INTEGER NOT NULL DEFAULT 0,
    new_flows        INTEGER NOT NULL DEFAULT 0,
    querylog_lines   INTEGER NOT NULL DEFAULT 0,
    querylog_bytes   INTEGER NOT NULL DEFAULT 0,
    skipped_bytes    INTEGER NOT NULL DEFAULT 0,
    parse_errors     INTEGER NOT NULL DEFAULT 0,
    unresolved_ips   INTEGER NOT NULL DEFAULT 0,
    attribution_size INTEGER NOT NULL DEFAULT 0,
    cursor_inode     INTEGER NOT NULL DEFAULT 0,
    cursor_offset    INTEGER NOT NULL DEFAULT 0
);
INSERT INTO collector_status (id) VALUES (1);
