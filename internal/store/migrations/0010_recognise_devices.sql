-- Wi-Fi devices are asked for the name they announce, so a device that comes
-- back with a new private address can be recognised.

-- The last name and hardware model the device gave ('' = never answered).
ALTER TABLE devices ADD COLUMN learned_name  TEXT NOT NULL DEFAULT '';
ALTER TABLE devices ADD COLUMN learned_model TEXT NOT NULL DEFAULT '';

-- Set while a device is assigned because it was recognised as another one:
-- which device, and when (unix seconds; 0 = assigned by a person).
ALTER TABLE devices ADD COLUMN recognised_from INTEGER REFERENCES devices (id) ON DELETE SET NULL;
ALTER TABLE devices ADD COLUMN recognised_at   INTEGER NOT NULL DEFAULT 0;

-- Whether the device may be assigned automatically: never once a person
-- unassigned it; rejected when they said it is not the recognised device.
ALTER TABLE devices ADD COLUMN auto_assign TEXT NOT NULL DEFAULT 'allowed'
    CHECK (auto_assign IN ('allowed', 'never', 'rejected'));

-- An unassigned device that was claimed or labelled before has been in a
-- person's hands, and they left it unassigned: do not overrule that.
UPDATE devices SET auto_assign = 'never'
WHERE person_id IS NULL AND (claimed_by <> '' OR label <> '');
