-- A won practice game adds minutes to the allowance of the quota period it
-- was won in (created_at) instead of lifting the block between two times.
-- SQLite cannot make a column optional, so the table is rebuilt. Existing
-- breaks keep their times in old_start and old_until as history; nothing
-- reads them. A part of a minute counts as a whole one.
CREATE TABLE new_grants (
    id         INTEGER PRIMARY KEY,
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    group_id   INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    round_id   TEXT    NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    minutes    INTEGER NOT NULL CHECK (minutes >= 0),
    old_start  INTEGER,
    old_until  INTEGER
);
INSERT INTO new_grants (id, person_id, group_id, round_id, created_at, minutes, old_start, old_until)
SELECT id, person_id, group_id, round_id, created_at, MAX(until - start + 59, 0) / 60, start, until FROM grants;
DROP TABLE grants;
ALTER TABLE new_grants RENAME TO grants;
CREATE INDEX grants_person_group ON grants (person_id, group_id, created_at);
CREATE INDEX grants_created ON grants (created_at);
