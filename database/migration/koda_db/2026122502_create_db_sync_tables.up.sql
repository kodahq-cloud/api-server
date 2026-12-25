-- E2E encrypted per-entity sync tables for Koda DB.
-- Sensitive fields stay inside encrypted_payload; only IDs, relations,
-- revision, tombstone (deleted_at), and UTC timestamps are exposed for fast delta sync.

CREATE TABLE IF NOT EXISTS db.sync_state (
    user_id UUID PRIMARY KEY REFERENCES public.users(id) ON DELETE CASCADE,
    revision BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS db.connection_folders (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    parent_id UUID REFERENCES db.connection_folders(id) ON DELETE CASCADE,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_db_connection_folders_user_rev ON db.connection_folders(user_id, revision);
CREATE INDEX IF NOT EXISTS idx_db_connection_folders_parent_id ON db.connection_folders(parent_id);

CREATE TABLE IF NOT EXISTS db.connections (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    folder_id UUID REFERENCES db.connection_folders(id) ON DELETE SET NULL,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_db_connections_user_rev ON db.connections(user_id, revision);
CREATE INDEX IF NOT EXISTS idx_db_connections_folder_id ON db.connections(folder_id);

CREATE TABLE IF NOT EXISTS db.worksheets (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    connection_id UUID REFERENCES db.connections(id) ON DELETE CASCADE,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_db_worksheets_user_rev ON db.worksheets(user_id, revision);
CREATE INDEX IF NOT EXISTS idx_db_worksheets_connection_id ON db.worksheets(connection_id);

CREATE TABLE IF NOT EXISTS db.workspaces (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_db_workspaces_user_rev ON db.workspaces(user_id, revision);

CREATE TABLE IF NOT EXISTS db.query_snippets (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_db_query_snippets_user_rev ON db.query_snippets(user_id, revision);

CREATE TABLE IF NOT EXISTS db.settings (
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    key VARCHAR(255) NOT NULL,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    PRIMARY KEY (user_id, key)
);

CREATE INDEX IF NOT EXISTS idx_db_settings_user_rev ON db.settings(user_id, revision);
