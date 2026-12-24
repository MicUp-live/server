-- Host Queue Version Resolution & Playback Stamping: record the exact
-- backing-track disc and brand played when a request is completed.
-- Aurora DSQL requires ADD COLUMN without inline NOT NULL or DEFAULT.

ALTER TABLE event_requests ADD COLUMN IF NOT EXISTS played_disc TEXT;

ALTER TABLE event_requests ADD COLUMN IF NOT EXISTS played_brand TEXT;
