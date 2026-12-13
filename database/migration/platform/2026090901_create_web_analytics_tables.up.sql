CREATE TABLE IF NOT EXISTS web_visitor_sessions (
    id UUID PRIMARY KEY,
    session_id VARCHAR(128) NOT NULL,
    visit_date DATE NOT NULL DEFAULT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date,
    last_path VARCHAR(255) NOT NULL DEFAULT '/',
    user_agent TEXT NOT NULL DEFAULT '',
    first_seen_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (session_id, visit_date)
);

CREATE INDEX IF NOT EXISTS idx_web_visitor_sessions_visit_date
    ON web_visitor_sessions(visit_date);

CREATE INDEX IF NOT EXISTS idx_web_visitor_sessions_last_seen_at
    ON web_visitor_sessions(last_seen_at DESC);

CREATE TABLE IF NOT EXISTS app_release_download_events (
    id UUID PRIMARY KEY,
    download_id UUID NOT NULL REFERENCES app_release_downloads(id) ON DELETE CASCADE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_release_download_events_created_at
    ON app_release_download_events(created_at);
