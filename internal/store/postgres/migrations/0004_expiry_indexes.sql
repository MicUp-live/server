-- M1: the scheduled expired-row sweeper selects events and event_requests by
-- expires_at. auth_sessions, webauthn_sessions, idempotency_records, and
-- rate_limits already have expires_at indexes from 0001. Aurora DSQL builds
-- these with CREATE INDEX ASYNC (see rewriteForDSQL).

CREATE INDEX IF NOT EXISTS idx_events_expires_at ON events (expires_at);

CREATE INDEX IF NOT EXISTS idx_event_requests_expires_at ON event_requests (expires_at);
