-- Host-managed per-show list of muted/blocked anonymous singer device IDs.
ALTER TABLE events ADD COLUMN IF NOT EXISTS blocked_singer_devices JSONB;
