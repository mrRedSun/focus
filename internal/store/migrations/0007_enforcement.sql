-- Phase 3, enforcement: blocks applied on the router.

-- Per group: shadow (evaluate only, the default for every existing group)
-- or enforce (apply blocks on the router). Deploying this changes nothing
-- until the owner switches a group.
ALTER TABLE groups ADD COLUMN mode TEXT NOT NULL DEFAULT 'shadow' CHECK (mode IN ('shadow', 'enforce'));

-- The shared address table counts strong and co-hosted answers together.
-- Blocking needs strong ones apart: an address known only through a
-- co-hosted name (gvt1.com on YouTube's caches) must never be blocked.
ALTER TABLE shared_address_groups ADD COLUMN strong_sightings INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shared_address_groups ADD COLUMN strong_last_seen INTEGER NOT NULL DEFAULT 0;
-- Rows stored so far cannot be split. For a group without a co-hosted name
-- every sighting came from a strong name (a removed co-hosted suffix made
-- the collector forget the group's sightings). A group with one keeps 0
-- strong sightings and relearns them from new answers, so none of its
-- addresses is blockable until a strong name is answered again.
UPDATE shared_address_groups SET strong_sightings = sightings, strong_last_seen = last_seen
WHERE group_id NOT IN (SELECT group_id FROM group_domains WHERE class = 'cohosted');

-- "Unblock for today": an exception to a person's block of a group until
-- the block's end (the next reset of a daily quota). Kept as the log of who
-- unblocked what and when.
CREATE TABLE unblocks (
    id         INTEGER PRIMARY KEY,
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    group_id   INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    until      INTEGER NOT NULL,
    created_by TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX unblocks_until ON unblocks (until);

-- Blocks the router confirmed (real blocks), apart from would_be_blocks,
-- which the policy computes in both modes. One row per block start.
CREATE TABLE enforced_blocks (
    person_id     INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    group_id      INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    start_min     INTEGER NOT NULL,
    end_min       INTEGER NOT NULL,
    first_applied INTEGER NOT NULL,
    last_applied  INTEGER NOT NULL,
    addresses     INTEGER NOT NULL,
    devices       INTEGER NOT NULL,
    PRIMARY KEY (person_id, group_id, start_min)
) WITHOUT ROWID;
CREATE INDEX enforced_blocks_end ON enforced_blocks (end_min);

-- The outcome of the latest apply on the router.
CREATE TABLE enforcement_status (
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    state           TEXT    NOT NULL DEFAULT '',
    last_attempt_at INTEGER NOT NULL DEFAULT 0,
    last_success_at INTEGER NOT NULL DEFAULT 0,
    last_error      TEXT    NOT NULL DEFAULT '',
    lan_elements    INTEGER NOT NULL DEFAULT 0,
    wg_elements     INTEGER NOT NULL DEFAULT 0
);
INSERT INTO enforcement_status (id) VALUES (1);
