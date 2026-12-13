# Server Architecture: Modules

One binary, one database for now, split into **modules** so each can later
become its own service without a big rewrite.

| Module     | Scope | Examples |
|------------|-------|----------|
| `platform` | Global, product-agnostic | login, register, OAuth, sessions, private key/recovery, users, admin, invoice, payment, voucher, plans, renew, releases, feedback |
| `koda_api` | Koda API product data | workspace, project, folder, request, environment, chat, activity, test suites |
| `koda_db`  | (future) Koda DB product data | add when ready |

## Rules
1. Products (`koda_api`, `koda_db`) may depend on `platform` (user id, plan/entitlement via token or platform service). `platform` must **not** depend on a product.
2. No new FK from a platform table to a product table. (Existing exception: `invoices.workspace_id` → `workspaces`; replace with a plain `subject_id` + `product` column when splitting.)
3. A new product gets its own: migration folder, `registerXRoutes`, gRPC registrations, handlers/services/repos.

## Where things live
| Concern | Platform | Koda API | Koda DB |
|---|---|---|---|
| Domain | `internal/platform/domain/` | `internal/apps/koda_api/domain/` | _(add when needed)_ |
| Ports | `internal/platform/ports/` | `internal/apps/koda_api/ports/` | _(add when needed)_ |
| Services | `internal/platform/service/` | `internal/apps/koda_api/service/` | _(add when needed)_ |
| Repositories | `internal/platform/repository/postgres/` | `internal/apps/koda_api/repository/postgres/` | _(add when needed)_ |
| HTTP routes & handlers | `internal/platform/http/` | `internal/apps/koda_api/http/` | `internal/apps/koda_db/http/` |
| gRPC services | `internal/platform/grpc/` | `internal/apps/koda_api/grpc/` | _(add when needed)_ |
| Wire DI sets | `PlatformSet`, `PlatformGRPCSet` (`cmd/api/wire_sets.go`) | `KodaAPISet`, `KodaAPIExtraSet` (`cmd/api/wire_sets.go`) | `KodaDBSet` (`cmd/api/wire_sets.go`) |
| Migrations | `database/migration/platform/` | `database/migration/koda_api/` | `database/migration/koda_db/` |
| URL prefix | `/v1/platform/*` | `/v1/koda-api/*` | `/v1/koda-db/*` |

Legacy root paths (`/auth/login`, `/workspaces/...`) are still served as aliases
of the same handlers so released clients keep working. Remove them once clients
use the `/v1/*` prefixes.

## Migrations
All modules share one version sequence and one `schema_migrations` table
(`database/migration/migrate.go` merges the folders). Versions (`YYYYMMDDNN`)
must be unique across folders. For Koda DB: create `database/migration/koda_db/`,
add it to the `go:embed` line and `ModuleDirs`.

## Adding a product (e.g. Koda DB)
The Koda DB scaffold is already in place:
1. `database/migration/koda_db/` — add SQL files here, then register `koda_db/*.sql` and `"koda_db"` in `database/migration/migrate.go`.
2. `internal/adapters/http/routes_koda_db.go` — already mounted at `/v1/koda-db` in `router.go` with `AuthMiddleware`.
3. `cmd/api/wire_sets.go` — populate `KodaDBSet` and include it in `cmd/api/wire.go`, then run `go run github.com/google/wire/cmd/wire ./cmd/api`.
4. Add `services_koda_db.go` in `internal/adapters/grpc/` if Koda DB exposes gRPC endpoints.
5. Reuse `AuthMiddleware` / PASETO token from `platform` — do not duplicate login, register, invoice, or voucher logic.

## Next steps (when splitting into separate services/repos)
- Separate gRPC proto packages: `platform.v1` (auth, invoice, release, feedback) vs `koda-api.v1` (workspace, project, event, chat) — requires the `proto` repo and desktop/web client changes.
- Decouple `invoices.workspace_id` FK from `workspaces` (replace with a plain `subject_id` + `product` column when splitting databases).
- When splitting into separate binaries/services: platform issues tokens, products verify them (PASETO public-key) and call platform for entitlements.
