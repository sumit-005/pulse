# syntax=docker/dockerfile:1
# Build context is the repo root (see docker-compose.yml)

# Build stage: install workspace deps, build the static site
FROM node:24-alpine AS build
RUN npm install -g pnpm@12.23.0
WORKDIR /repo
COPY pnpm-workspace.yaml package.json pnpm-lock.yaml ./
COPY apps/dashboard/package.json apps/dashboard/
COPY packages/ui/package.json packages/ui/
RUN pnpm install --frozen-lockfile
COPY . .
RUN pnpm --filter @pulse/dashboard build

# Run stage: nginx serves the files and proxies /api to the Go service
FROM nginx:alpine
COPY apps/dashboard/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /repo/apps/dashboard/dist /usr/share/nginx/html
EXPOSE 80
