# 0001: Infrastructure in Docker, apps on the host during development

Date: 2026-11-27

## Context

Pulse has a Go API, a React dashboard, and infrastructure (Postgres now; Redis, NATS and MinIO later). Running everything in containers on macOS slows the edit-reload loop: file syncing into containers is slow, and Vite hot reload over mounted volumes is unreliable.

## Decision

- `docker compose up -d` starts infrastructure only.
- The Go API (`go run`) and the dashboard (`vite`) run directly on the Mac.
- A `full` Compose profile builds production images for the API and dashboard and runs the whole stack, to test what will actually ship.
- Images are multi-stage: Go builds a static binary into a distroless image; the dashboard builds static files served by nginx, which also proxies `/api`.

## Consequences

- Fast reloads during development, and production-like images available on demand.
- The same `/api` prefix works in both modes: Vite's proxy in development, nginx in containers.
- Two ways to run the stack, so both must be kept working.
