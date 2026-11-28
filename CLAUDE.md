# Pulse — notes for Claude

Pulse is a website uptime and incident platform. It is a **learning project**: the owner is a senior frontend engineer learning Go backend engineering and frontend architecture in depth. The full plan (phases, weekly tasks, done-when checklists) is in `docs/PLAN.md`.

## How to work with me

- **Claude writes the code, in small chunks; I observe.** Each chunk is one focused change (a migration, a query file, a handler). After each chunk, explain what was added: the concept, the problem it solves, the Go idioms used and the common mistakes avoided. Then stop so I can read it and ask questions before the next chunk.
- Prefer clear, idiomatic code over clever code, with comments where a reader learning Go would get stuck.
- Add a technology only when the plan says it is needed. No GraphQL, queues or micro-frontends early.
- After each feature: tests, then a short decision record in `docs/decisions/` if a real choice was made.
- Keep a guide per week in `docs/guides/` (e.g. `week-2-database-and-auth.md`): what was built, the background, why it's done this way, alternatives, gotchas. Update it as each chunk lands.
- Keep explanations short and concrete. Point out Go idioms and common mistakes.

## Current status

- Phase 1, Week 1 done: `GET /healthz` server with graceful shutdown, Postgres in Docker, dashboard calling the API through the Vite proxy.
- Week 2 chunks done: (1) migrations for organizations, users, memberships; (2) sqlc queries + pgx; (3) pgxpool, `/healthz` liveness vs `/readyz` readiness; (4) `POST /auth/signup` (bcrypt, one transaction, consistent error format); (5) `POST /auth/login` (JWT access token 15 min, hashed refresh token in an httpOnly cookie, timing-safe). Chunk 5 and `backend/requests.http` were left uncommitted while the owner reviews the code.
- Next: chunk 6 — auth middleware (user ID in context), `GET /me`, `POST /auth/refresh` (rotate the refresh token), `POST /auth/logout`. Then Week 3.

## Stack

- Backend: Go (standard library first; chi from Week 3), PostgreSQL with pgx + sqlc, golang-migrate, slog.
- Frontend: pnpm workspaces + Turborepo; `apps/dashboard` (Vite, React 19, TypeScript, Tailwind 4); `packages/ui` (design system).
- Later phases: Redis, GraphQL (gqlgen), Next.js status pages, gRPC, NATS JetStream, Module Federation, OpenTelemetry, k3s.

## Commands

```bash
docker compose up -d                       # Postgres (infrastructure only)
make api                                   # API on :8080 (sets DATABASE_URL for local Postgres)
make migrate-up                            # apply migrations; make sqlc regenerates Go from SQL
pnpm --filter @pulse/dashboard dev         # dashboard on :5173, proxies /api -> :8080
cd backend && go test -race ./...          # Go tests
pnpm typecheck && pnpm test                # frontend checks
docker compose --profile full up --build   # everything in containers (dashboard on :3000)
```

A `Makefile` wraps these (`make help`).

## Conventions

- Go: no global state; pass dependencies explicitly; small interfaces defined where they are used; wrap errors with `%w`; never ignore returned errors; `context` as the first parameter for anything that does I/O; table-driven tests.
- Layout: `backend/cmd/<binary>`, `backend/internal/<package>`, `backend/db/migrations`, `backend/db/queries`.
- Dev workflow: infrastructure runs in Docker, the Go API and Vite run on the host (see `docs/decisions/0001-dev-workflow.md`).
- Tooling: Go via Homebrew, Docker Desktop, Node 26, pnpm 12.
