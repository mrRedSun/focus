-- Earning minutes during a block with a practice game.

-- Per group: minutes a won round lifts the block for, and how many rounds
-- per quota day are rewarded (0 = no limit).
ALTER TABLE groups ADD COLUMN reward_min INTEGER NOT NULL DEFAULT 3;
ALTER TABLE groups ADD COLUMN reward_rounds INTEGER NOT NULL DEFAULT 5;

-- Rounds. id is a random token. state holds the questions and answers
-- (server-side only; the browser sees the current prompt). At most one
-- active round per person.
CREATE TABLE game_rounds (
    id          TEXT    PRIMARY KEY,
    person_id   INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    group_id    INTEGER REFERENCES groups (id) ON DELETE SET NULL,
    game        TEXT    NOT NULL,
    status      TEXT    NOT NULL CHECK (status IN ('active', 'won', 'expired', 'abandoned')),
    rewarded    INTEGER NOT NULL,
    started_at  INTEGER NOT NULL,
    expires_at  INTEGER NOT NULL,
    finished_at INTEGER NOT NULL DEFAULT 0,
    asked_at_ms INTEGER NOT NULL,
    seq         INTEGER NOT NULL,
    state       TEXT    NOT NULL
) WITHOUT ROWID;
CREATE UNIQUE INDEX game_rounds_one_active ON game_rounds (person_id) WHERE status = 'active';
CREATE INDEX game_rounds_started ON game_rounds (started_at);

-- Per person and fact (an unordered pair for multiplication): how often it
-- was asked, answered wrong, the correct streak and the answer time.
CREATE TABLE game_facts (
    person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    game      TEXT    NOT NULL,
    fact      TEXT    NOT NULL,
    attempts  INTEGER NOT NULL,
    wrong     INTEGER NOT NULL,
    streak    INTEGER NOT NULL,
    total_ms  INTEGER NOT NULL,
    last_at   INTEGER NOT NULL,
    PRIMARY KEY (person_id, game, fact)
) WITHOUT ROWID;

-- Earned breaks: an exception to a block over [start, until). One per won
-- round at most.
CREATE TABLE grants (
    id         INTEGER PRIMARY KEY,
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    group_id   INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    round_id   TEXT    NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    start      INTEGER NOT NULL,
    until      INTEGER NOT NULL
);
CREATE INDEX grants_until ON grants (until);
CREATE INDEX grants_person_group ON grants (person_id, group_id, created_at);
