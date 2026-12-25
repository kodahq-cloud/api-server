-- E2E encrypted vault sync tables for Koda DB.
-- Vault table names, keys, and values stay inside encrypted_payload; only UUID IDs,
-- relations, revision, tombstone (deleted_at), and UTC timestamps are exposed.

CREATE TABLE IF NOT EXISTS db.vault_tables (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    connection_id UUID REFERENCES db.connections(id) ON DELETE CASCADE,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_db_vault_tables_user_rev ON db.vault_tables(user_id, revision);
CREATE INDEX IF NOT EXISTS idx_db_vault_tables_connection_id ON db.vault_tables(connection_id);

CREATE TABLE IF NOT EXISTS db.vault_entries (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    connection_id UUID REFERENCES db.connections(id) ON DELETE CASCADE,
    table_id UUID REFERENCES db.vault_tables(id) ON DELETE CASCADE,
    encrypted_payload TEXT NOT NULL DEFAULT '',
    revision BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_db_vault_entries_user_rev ON db.vault_entries(user_id, revision);
CREATE INDEX IF NOT EXISTS idx_db_vault_entries_connection_id ON db.vault_entries(connection_id);
CREATE INDEX IF NOT EXISTS idx_db_vault_entries_table_id ON db.vault_entries(table_id);
