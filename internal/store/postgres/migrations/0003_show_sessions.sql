-- H2: scope queue history to a show session so restarted or recurring shows
-- stop carrying earlier nights into placement and turn counts. A clearing
-- restart assigns events.current_session_id and requests record the session
-- they were admitted in. Aurora DSQL requires ADD COLUMN without inline NOT NULL or
-- DEFAULT constraints: NULL is the legacy pre-session history, so readers
-- compare COALESCE(..., '').

ALTER TABLE events ADD COLUMN IF NOT EXISTS current_session_id TEXT;

ALTER TABLE event_requests ADD COLUMN IF NOT EXISTS session_id TEXT;

CREATE INDEX IF NOT EXISTS idx_event_requests_event_session ON event_requests (event_id, session_id);
