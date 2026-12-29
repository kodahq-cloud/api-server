CREATE TABLE IF NOT EXISTS api.workspace_resource_access (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES api.workspaces(id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    resource_type VARCHAR(32) NOT NULL,
    resource_id VARCHAR(255) NOT NULL,
    has_access BOOLEAN NOT NULL DEFAULT TRUE,
    role VARCHAR(32) NOT NULL DEFAULT 'member',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (workspace_id, user_id, resource_type, resource_id)
);

CREATE INDEX IF NOT EXISTS idx_ws_resource_access_ws_user
    ON api.workspace_resource_access (workspace_id, user_id);
