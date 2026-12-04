# Database Migrations

Migration files in this directory follow the timestamp naming format:

```text
YYYYMMDDNN_name.up.sql
YYYYMMDDNN_name.down.sql
```

Where:
- `YYYY`: 4-digit Year (e.g., `2026`)
- `MM`: 2-digit Month (e.g., `08`)
- `DD`: 2-digit Day (e.g., `14`)
- `NN`: 2-digit sequence number for that day starting from `01` (e.g., `01`, `02`)
- `name`: Brief description in snake_case (e.g., `create_users_table`)

### Example:
- `2026081401_create_users_table.up.sql`
- `2026081401_create_users_table.down.sql`
