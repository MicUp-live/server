-- M4: Per-device anonymous singer identity for fair priority and request limits
ALTER TABLE event_requests ADD COLUMN IF NOT EXISTS singer_device_id TEXT;
