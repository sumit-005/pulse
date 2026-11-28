# 0002: sqlc and pgx for database access

Date: 2026-11-27

## Context

The API needs typed, safe access to PostgreSQL. The options in Go are raw driver calls (`database/sql` or pgx directly), an ORM (GORM, ent), or a code generator that turns SQL into Go (sqlc). This is also a learning project: understanding the SQL that runs matters more than writing less code.

## Decision

- **pgx v5** as the driver, used directly rather than through `database/sql`. It is the most complete Postgres driver for Go, supports Postgres types natively, and includes a connection pool (`pgxpool`).
- **sqlc** to generate Go from hand-written SQL in `backend/db/queries/`. It reads the schema from the migrations, so the migrations are the single source of truth.
- Generated code lives in `backend/internal/db/` and is never edited by hand.
- Logic that needs more than one query (transactions, mapping Postgres errors to Go errors) lives in `backend/internal/store/`.
- `timestamptz` maps to `time.Time` for NOT NULL columns.

## Consequences

- Every query is visible plain SQL; mistakes in column or table names fail at `make sqlc` time, not at runtime.
- Queries use placeholders (`$1`), so SQL injection isn't possible.
- Dynamic queries (optional filters, variable sorting) are harder than with an ORM and may need careful SQL or a small hand-written query.
- Tied to Postgres. That's acceptable: the plan uses Postgres-specific features (SKIP LOCKED, advisory locks, partitioning).
