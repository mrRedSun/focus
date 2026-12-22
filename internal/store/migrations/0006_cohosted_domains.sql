-- A fourth domain class, 'cohosted': another service served from a group's
-- own strong addresses. Found live: a client looked up many
-- rrN---sn-*.gvt1.com names (Google's download CDN), which resolve to the
-- same video cache servers as rrN---sn-*.googlevideo.com. Outside the
-- catalogue every such answer was a collision, so the YouTube addresses it
-- shared became ambiguous in the shared address table for 14 days, and a
-- device whose DNS the router cannot see was no longer counted at all.
--
-- SQLite cannot change a CHECK constraint, so group_domains is rebuilt with
-- the same columns and keys. Nothing references it.
CREATE TABLE group_domains_new (
    group_id INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    suffix   TEXT    NOT NULL UNIQUE,
    class    TEXT    NOT NULL CHECK (class IN ('strong', 'shared', 'exempt_marker', 'cohosted')),
    PRIMARY KEY (group_id, suffix)
);
INSERT INTO group_domains_new (group_id, suffix, class) SELECT group_id, suffix, class FROM group_domains;
DROP TABLE group_domains;
ALTER TABLE group_domains_new RENAME TO group_domains;

-- The seed has gvt1.com for new databases; this adds it to an existing group
-- named "YouTube", once, unless a group already lists the suffix. The
-- addresses it already made ambiguous carry a gvt1.com cause row
-- (shared_address_causes), which the first poll after the start heals into
-- YouTube sightings. Times without a cause (other_seen) are left alone: what
-- caused them is not known.
INSERT INTO group_domains (group_id, suffix, class)
SELECT g.id, 'gvt1.com', 'cohosted'
FROM groups g
WHERE g.name = 'YouTube'
  AND NOT EXISTS (SELECT 1 FROM group_domains d WHERE d.suffix = 'gvt1.com');
