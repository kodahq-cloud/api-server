-- E2E encrypted per-entity sync tables for Koda Term.
-- Sensitive fields stay inside encrypted_payload; only IDs, relations,
-- revision, tombstone (deleted_at), and UTC timestamps are exposed for fast delta sync.

CREATE TABLE IF NOT EXISTS term.sync_state (
    workspace_id UUID PRIMARY KEY REFERENCES api.workspaces(id) ON DELETE CASCADE,
    revision BIGINT NOT NULL DEFAULT 0,
    updated_by UUID REFERENCES public.users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_term_sync_state_updated_by ON term.sync_state(updated_by);

CREATE TABLE IF NOT EXISTS term.folders (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES api.workspaces(id) ON DELETE CASCADE,
    parent_id UUID REFERENCES term.folders(id) ON DELETE CASCADE,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    updated_by UUID REFERENCES public.users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_term_folders_workspace_rev ON term.folders(workspace_id, revision);
CREATE INDEX IF NOT EXISTS idx_term_folders_parent_id ON term.folders(parent_id);

CREATE TABLE IF NOT EXISTS term.keychain_items (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES api.workspaces(id) ON DELETE CASCADE,
    kind VARCHAR(32) NOT NULL CHECK (kind IN ('private_key', 'credentials')),
    linked_key_id UUID REFERENCES term.keychain_items(id) ON DELETE SET NULL,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    updated_by UUID REFERENCES public.users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_term_keychain_workspace_rev ON term.keychain_items(workspace_id, revision);
CREATE INDEX IF NOT EXISTS idx_term_keychain_linked_key ON term.keychain_items(linked_key_id);

CREATE TABLE IF NOT EXISTS term.hosts (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES api.workspaces(id) ON DELETE CASCADE,
    folder_id UUID REFERENCES term.folders(id) ON DELETE CASCADE,
    keychain_id UUID REFERENCES term.keychain_items(id) ON DELETE SET NULL,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    updated_by UUID REFERENCES public.users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_term_hosts_workspace_rev ON term.hosts(workspace_id, revision);
CREATE INDEX IF NOT EXISTS idx_term_hosts_folder_id ON term.hosts(folder_id);
CREATE INDEX IF NOT EXISTS idx_term_hosts_keychain_id ON term.hosts(keychain_id);

CREATE TABLE IF NOT EXISTS term.snippets (
    id UUID PRIMARY KEY,
    workspace_id UUID NOT NULL REFERENCES api.workspaces(id) ON DELETE CASCADE,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    updated_by UUID REFERENCES public.users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_term_snippets_workspace_rev ON term.snippets(workspace_id, revision);
