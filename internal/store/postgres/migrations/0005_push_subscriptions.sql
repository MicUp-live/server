-- H3: store browser Web Push subscriptions bound to an active song request so
-- singers receive lock-screen "On Deck" and "Up Next" stage alerts.
-- Aurora DSQL-safe: no foreign keys, indexes rewritten to ASYNC on DSQL.

CREATE TABLE IF NOT EXISTS push_subscriptions (
    request_id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL,
    endpoint TEXT NOT NULL,
    p256dh TEXT NOT NULL,
    auth TEXT NOT NULL,
    notified_on_deck BOOLEAN NOT NULL DEFAULT FALSE,
    notified_up_next BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_push_subscriptions_event_id ON push_subscriptions (event_id);

CREATE INDEX IF NOT EXISTS idx_push_subscriptions_expires_at ON push_subscriptions (expires_at);
