ALTER TABLE term.sync_state
    ADD COLUMN IF NOT EXISTS encrypted_payload TEXT NOT NULL DEFAULT '';
