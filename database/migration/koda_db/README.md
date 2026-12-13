# Koda DB Migrations

Place Koda DB product SQL migrations here using the shared `YYYYMMDDNN_name.up.sql` / `.down.sql` naming convention.

When adding the first `.sql` file in this directory:
1. Add `koda_db/*.sql` to the `//go:embed` directive in `../migrate.go`.
2. Add `"koda_db"` to `ModuleDirs` in `../migrate.go`.

Keep versions (`YYYYMMDDNN`) globally unique across `platform/`, `koda_api/`, and `koda_db/`.
Do not add foreign keys from `platform/` tables into `koda_db/` tables.
