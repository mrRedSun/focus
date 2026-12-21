-- What made shared addresses ambiguous: the registrable domain (eTLD+1) of
-- the names behind their other and shared sightings, the most recent few per
-- address. Kept only for addresses with a group sighting; for any other
-- address shared_addresses keeps only the times, as before. From now on
-- shared_addresses.other_seen and shared_seen hold the sightings that have
-- no cause row here; rows written before this migration have no causes and
-- keep their times.
CREATE TABLE shared_address_causes (
    addr      TEXT    NOT NULL REFERENCES shared_addresses (addr) ON DELETE CASCADE,
    domain    TEXT    NOT NULL,
    kind      TEXT    NOT NULL CHECK (kind IN ('other', 'shared')),
    last_seen INTEGER NOT NULL,
    PRIMARY KEY (addr, domain, kind)
) WITHOUT ROWID;

-- Per group, the top causes of its ambiguous addresses, rewritten every
-- poll for the Collector page. domain '' stands for sightings without a
-- recorded cause.
CREATE TABLE shared_collisions (
    group_id  INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    domain    TEXT    NOT NULL,
    kind      TEXT    NOT NULL CHECK (kind IN ('other', 'shared')),
    addresses INTEGER NOT NULL,
    last_seen INTEGER NOT NULL,
    PRIMARY KEY (group_id, domain, kind)
) WITHOUT ROWID;
