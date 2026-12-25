DROP INDEX IF EXISTS idx_db_vault_entries_table_id;
DROP INDEX IF EXISTS idx_db_vault_entries_connection_id;
DROP INDEX IF EXISTS idx_db_vault_entries_user_rev;
DROP TABLE IF EXISTS db.vault_entries;

DROP INDEX IF EXISTS idx_db_vault_tables_connection_id;
DROP INDEX IF EXISTS idx_db_vault_tables_user_rev;
DROP TABLE IF EXISTS db.vault_tables;
