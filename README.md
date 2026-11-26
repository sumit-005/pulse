# Pulse

A website uptime and incident platform, built to learn Go backend engineering and frontend architecture in depth.

## Layout

```text
backend/            Go module (API, later scheduler, probes, notifier)
apps/dashboard/     React + Vite dashboard
packages/ui/        Shared design system
docs/decisions/     Short records of why things are the way they are
```

## Daily development

Infrastructure runs in Docker; the Go API and the dashboard run on your Mac for fast reloads.

```bash
make infra       # start Postgres
make api         # Go API on :8080
make dashboard   # dashboard on :5173 (proxies /api to :8080)
```

Open http://localhost:5173 — the page shows whether the API is reachable.

## Production-like run

```bash
make full        # builds the API and dashboard images and runs everything
```

Dashboard: http://localhost:3000. Stop with `make full-down`.

## Other commands

```bash
make help        # list all commands
make test        # Go tests (with the race detector) and frontend tests
make lint        # golangci-lint
```
