-- Per-minute usage is stored only for devices assigned to a person. v1
-- covers only the owner's own devices; other household members' devices
-- must not have their usage recorded.

-- ignored: nothing but the identity and this flag is kept for the device.
-- assigned_at: usage is stored from this moment (unix seconds; 0 keeps the
-- history of devices assigned before this migration).
ALTER TABLE devices ADD COLUMN ignored INTEGER NOT NULL DEFAULT 0;
ALTER TABLE devices ADD COLUMN assigned_at INTEGER NOT NULL DEFAULT 0;

-- Unassigned devices keep only which groups they touched and when last.
CREATE TABLE device_groups (
    device_id INTEGER NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    group_id  INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    last_seen INTEGER NOT NULL,
    PRIMARY KEY (device_id, group_id)
) WITHOUT ROWID;

INSERT INTO device_groups (device_id, group_id, last_seen)
SELECT u.device_id, u.group_id, MAX(u.minute) * 60
FROM usage_minutes u JOIN devices d ON d.id = u.device_id
WHERE d.person_id IS NULL
GROUP BY u.device_id, u.group_id;

-- The owner's intent: delete the per-minute usage already stored for
-- devices that are not assigned to a person (only the summary above stays).
DELETE FROM usage_minutes
WHERE device_id IN (SELECT id FROM devices WHERE person_id IS NULL);

ALTER TABLE collector_status ADD COLUMN pending_flows INTEGER NOT NULL DEFAULT 0;
ALTER TABLE collector_status ADD COLUMN backfilled_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE collector_status ADD COLUMN pending_dropped INTEGER NOT NULL DEFAULT 0;
