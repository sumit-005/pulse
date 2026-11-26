# Pulse plan

Source of truth for scope and order. Original doc: "Pulse: Go + Frontend Architecture Learning Project" (claude.ai artifact 8D1cv1xzMDtdG2PaKB2DTo). Tick boxes here as work lands.

## Principles

- Go is the main character: standard library first, frameworks only after you know what they hide.
- Each technology arrives only when a real problem needs it. No GraphQL, queue or micro-frontends in Phase 1.
- One service and one app until Phase 3, then split where the strain shows.
- Load comes from the flaky-target simulator, never from sites we don't own.
- Build the core yourself. Read other code when stuck, never copy it.
- Pace: ~10 h/week. Phase 1 ≈ 6 weeks, Phase 2 ≈ 8, Phase 3 ≈ 10.

## Phase 1: Foundation (~6 weeks)

Goal: a working single-service product. Log in, add monitors, see them checked, see uptime and latency charts.

### Week 1: Go basics and skeleton
- [x] A Tour of Go, Learn Go with Tests (up to maps and DI)
- [x] Monorepo layout, `go mod init`
- [x] `GET /healthz` with plain net/http, JSON, graceful shutdown
- [x] Docker Compose with Postgres

### Week 2: Database and auth
- [ ] golang-migrate migrations for users, organizations
- [ ] sqlc generating typed queries over pgx
- [ ] Sign up and log in: bcrypt, JWT access token, refresh token in an httpOnly cookie
- [ ] Auth middleware that puts the user into context
- [ ] Table-driven handler tests with httptest

### Week 3: Monitors API
- [ ] Monitors CRUD (URL, method, interval, timeout, expected status)
- [ ] Validation, one consistent error format, cursor pagination
- [ ] Rewrite routing with chi and compare
- [ ] slog structured logging, request IDs in middleware

### Week 4: The checker
- [ ] HTTP check with `context.WithTimeout` and a tuned `http.Client`
- [ ] Scheduler: ticker finds due monitors, feeds a bounded worker pool via a channel
- [ ] Save results; uptime % and p95 latency in SQL
- [ ] Flaky-target simulator v1 (own binary): slow, down, flapping, erroring endpoints
- [ ] Run with `-race`, fix findings

### Week 5: Frontend foundation
- [ ] packages/ui: tokens, Button, Input, Dialog, Table, in Storybook
- [ ] apps/dashboard: login, signup, protected routes
- [ ] TanStack Query; monitor list and create/edit forms with React Hook Form + Zod

### Week 6: Charts, polish, tests
- [ ] Monitor detail: latency chart, uptime bar, recent checks
- [ ] "Check now" button
- [ ] Vitest + Testing Library + MSW for main flows
- [ ] Multi-stage Go Dockerfile; whole stack starts with one command
- [ ] README and decision records (why chi, why sqlc)

### Phase 1 is done when
- [ ] `docker compose up` starts Postgres, API, simulator and dashboard
- [ ] 500 simulated monitors checked on schedule, no slow target blocks others
- [ ] Uptime and latency show correctly on the dashboard
- [ ] `go test -race ./...` and `pnpm test` pass
- [ ] You can explain every line of the scheduler and worker pool

## Phase 2: Engineering (~8 weeks)

Goal: reliable and real-time; second and third frontends. Still one Go service.

### 2.1 Reliable jobs (weeks 7–8)
- [ ] Postgres job table with `SELECT ... FOR UPDATE SKIP LOCKED`
- [ ] Retries with exponential backoff + jitter; stuck-job recovery
- [ ] Graceful shutdown that finishes in-flight checks
- [ ] Integration tests with testcontainers

### 2.2 Incidents and alerts (weeks 9–10)
- [ ] Incident state machine (up, degraded, down, recovering); open after N failures, never twice
- [ ] Email alerts; HMAC-signed, retried, idempotent webhooks
- [ ] Organizations, members, roles (owner, admin, viewer)
- [ ] Redis for rate limiting and caching hot uptime numbers

### 2.3 Real-time and GraphQL (weeks 11–12)
- [ ] Live results over WebSockets or SSE, batched every 500 ms
- [ ] GraphQL with gqlgen + dataloaders
- [ ] Live check log with TanStack Table + Virtual (10,000 rows smooth)
- [ ] Browser checks with chromedp; screenshots to MinIO via presigned URL
- [ ] Prometheus metrics: checks/s, queue depth, check latency

### 2.4 Status pages, builder, widget (weeks 13–14)
- [ ] apps/status: Next.js App Router, Server Components, revalidated on incident change, per-tenant themes
- [ ] Status page builder: dnd-kit, undo/redo, live preview
- [ ] apps/widget: Web Component badge, size budget in CI
- [ ] i18n (two languages), axe checks, Playwright e2e
- [ ] k6: 5,000 simulated targets, record checks/s and p99

### Phase 2 is done when
- [ ] Killing the API mid-run loses no checks, creates no duplicate incidents
- [ ] A flapping target produces one incident, not twenty alerts
- [ ] A status page updates within seconds of an incident, no redeploy
- [ ] You can explain channels vs mutexes, SKIP LOCKED, Next.js revalidation

## Phase 3: Industrial grade (~10 weeks)

Goal: split where Phase 2 showed strain, run it like a production platform.

### 3.1 Services and gRPC (weeks 15–17)
- [ ] Split into API, Scheduler, Probe, Notifier, Simulator
- [ ] Protobuf contracts; probes stream results over gRPC
- [ ] Interceptors (auth, deadlines, logging); deadline propagation
- [ ] Scheduler leader election with Postgres advisory locks

### 3.2 Events and data at scale (weeks 18–19)
- [ ] NATS JetStream; transactional outbox; idempotent consumers
- [ ] Time-partitioned results; 1 min / 1 h rollups; retention
- [ ] Replayable incident event log

### 3.3 Micro-frontends (weeks 20–21)
- [ ] Module Federation: Shell, Monitors, Incidents, Status page builder
- [ ] Design system + React as singletons; test version mismatch
- [ ] Runtime manifest; deploy one remote without the shell
- [ ] Error boundary per remote
- [ ] Cross-app comms via URL state + small event bus; shared types
- [ ] Measure cost; write down when you would not use MFEs

### 3.4 Collaboration and visualisation (week 22)
- [ ] Incident room: Yjs notes, Go relays/stores over WebSockets, live cursors
- [ ] deck.gl world map of probe regions + replay slider from the event log

### 3.5 Production operations (weeks 23–24)
- [ ] OpenTelemetry traces browser → DB; Grafana dashboards and SLOs
- [ ] pprof under a 10,000-target k6 run; fix top two hot spots
- [ ] SSO with Keycloak (OIDC)
- [ ] k3s + Helm; GitHub Actions CI/CD with rollback
- [ ] One real probe on Oracle Cloud Always Free
- [ ] Web Vitals and performance budgets in CI

### Phase 3 is done when
- [ ] Killing any service, or the scheduler leader, recovers without lost checks
- [ ] One trace crosses browser, gateway, gRPC and database
- [ ] Two probes in different places report into one dashboard
- [ ] Deploying the Incidents remote alone updates the dashboard

## Go deep dives (learn by needing it)

| Topic | Where in Pulse | Phase |
|---|---|---|
| HTTP transport internals | Checker's `http.Client`, keep-alive, closing bodies; `httptrace` waterfall | 1 |
| io.Reader / io.Writer | `io.LimitReader` on bodies, streamed CSV, streamed screenshot upload | 1, 2 |
| Errors | `%w`, `errors.Is`/`As`, custom API error types | 1 |
| Interfaces | Small consumer-side interfaces (store, notifier, clock) | 1 |
| Time | Ticker drift, monotonic clock, fake clock in tests | 1 |
| Generics | Worker pool, typed pagination, typed event bus | 1, 2 |
| Concurrency patterns | errgroup, semaphores, fan-out/fan-in, goleak | 2 |
| Memory model, sync/atomic | Race fixes, lock-free live counters | 2 |
| DNS and TLS | DNS check type, cert-expiry alerts | 2 |
| Cryptography | HMAC webhooks, JWT signing, key rotation | 2 |
| Fuzz testing | Monitor config parser, webhook signature verifier | 2 |
| Reflection | How encoding/json uses tags; tiny validator (exercise) | 2 |
| Build tooling | `go:embed` migrations, build tags, ARM cross-compile, `go.work` | 2, 3 |
| Scheduler (G, M, P) | `go tool trace`, `GODEBUG=schedtrace` under load | 3 |
| Escape analysis | `-gcflags=-m` on the hot path | 3 |
| Garbage collector | `GOGC`, `GOMEMLIMIT` under 10,000 targets | 3 |

## Out of scope

Kafka (NATS is enough), offline-first PWA (maybe later), Python, routing algorithms.

## Questions to answer by the end

- What happens from TCP accept to your handler in a Go HTTP server?
- When do you use a channel and when a mutex?
- How do you prevent and detect goroutine leaks?
- How do 10,000 scheduled checks run without exhausting memory or sockets?
- How do two workers avoid running the same job?
- How does an event survive when the DB commit succeeds but publishing fails?
- How does Module Federation share React between separately deployed apps?
- When would you not use micro-frontends or GraphQL?
