-- The shared address table: which groups' strong names each address
-- answered, learned from every client's DNS answers. It holds address facts
-- only and never records which device looked an address up.

-- other_seen: last answer for a name outside the catalogue or an
-- exempt-marker name; shared_seen: last answer for a shared-class name
-- (unix seconds, 0 = none within the retention).
CREATE TABLE shared_addresses (
    addr        TEXT    PRIMARY KEY,
    other_seen  INTEGER NOT NULL DEFAULT 0,
    shared_seen INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;

-- Strong-class sightings per address and group.
CREATE TABLE shared_address_groups (
    addr       TEXT    NOT NULL REFERENCES shared_addresses (addr) ON DELETE CASCADE,
    group_id   INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    first_seen INTEGER NOT NULL,
    last_seen  INTEGER NOT NULL,
    sightings  INTEGER NOT NULL,
    PRIMARY KEY (addr, group_id)
) WITHOUT ROWID;

-- Per group, how many addresses the table can use (exclusive) or not
-- (ambiguous), rewritten every poll for the Collector page.
CREATE TABLE shared_address_summary (
    group_id  INTEGER PRIMARY KEY REFERENCES groups (id) ON DELETE CASCADE,
    exclusive INTEGER NOT NULL,
    ambiguous INTEGER NOT NULL
);

-- The part of bytes attributed through the shared address table.
ALTER TABLE usage_minutes ADD COLUMN shared_bytes INTEGER NOT NULL DEFAULT 0;

ALTER TABLE collector_status ADD COLUMN shared_size INTEGER NOT NULL DEFAULT 0;
ALTER TABLE collector_status ADD COLUMN shared_dropped INTEGER NOT NULL DEFAULT 0;
ALTER TABLE collector_status ADD COLUMN shared_bytes INTEGER NOT NULL DEFAULT 0;
