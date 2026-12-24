CREATE TABLE IF NOT EXISTS api.workspaces (
    id UUID PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    current_period_start TIMESTAMPTZ,
    subscription_end_at TIMESTAMPTZ,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_workspaces_status ON api.workspaces(status);
CREATE INDEX IF NOT EXISTS idx_workspaces_deleted_at ON api.workspaces(deleted_at);

CREATE TABLE IF NOT EXISTS api.workspace_users (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES api.workspaces(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    role VARCHAR(20) NOT NULL DEFAULT 'member',
    invite_key VARCHAR(255),
    dek_encrypted TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_workspace_user UNIQUE (workspace_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_workspace_users_workspace_id ON api.workspace_users(workspace_id);
CREATE INDEX IF NOT EXISTS idx_workspace_users_user_id ON api.workspace_users(user_id);
CREATE INDEX IF NOT EXISTS idx_workspace_users_invite_key ON api.workspace_users(invite_key);
CREATE INDEX IF NOT EXISTS idx_workspace_users_pending_invites ON api.workspace_users(user_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_workspace_users_workspace_status ON api.workspace_users(workspace_id, status);
