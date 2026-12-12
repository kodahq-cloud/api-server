CREATE TABLE IF NOT EXISTS desktop_active_sessions (
    id UUID PRIMARY KEY,
    client_id VARCHAR(128) NOT NULL,
    visit_date DATE NOT NULL DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date,
    app_version VARCHAR(50) NOT NULL DEFAULT '',
    platform VARCHAR(50) NOT NULL DEFAULT '',
    first_seen_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (client_id, visit_date)
);

CREATE INDEX IF NOT EXISTS idx_desktop_active_sessions_visit_date
    ON desktop_active_sessions(visit_date);

CREATE INDEX IF NOT EXISTS idx_desktop_active_sessions_last_seen_at
    ON desktop_active_sessions(last_seen_at DESC);
