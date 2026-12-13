CREATE TABLE IF NOT EXISTS app_release_histories (
    id UUID PRIMARY KEY,
    release_id UUID NOT NULL REFERENCES app_releases(id) ON DELETE CASCADE,
    from_status VARCHAR(20) NOT NULL DEFAULT '',
    to_status VARCHAR(20) NOT NULL,
    action VARCHAR(30) NOT NULL,
    actor_id UUID NULL,
    actor_name VARCHAR(255) NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_app_release_histories_release_id
    ON app_release_histories(release_id, created_at DESC);
