-- "Unblock for today" is removed: earning minutes is the only way to lift a
-- block from the dashboard. Its log goes with it.
DROP INDEX unblocks_until;
DROP TABLE unblocks;
