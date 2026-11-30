# casino

Monorepo: Go backend + admin panel + web client + Telegram Mini App.

Server is the source of truth. There is no deposit or withdraw; admins credit and debit an internal balance.

```
backend/   Go API — HTTP public, HTTP admin, WebSocket, room loops, slot spin
admin/     Operations UI (username/password + ABAC → `/v1/admin`)
web/       Browser client
miniapp/   Telegram Mini App (React tables, PixiJS slots)
docs/      Function inventory and layout
```

Layout: [docs/repo-layout.md](docs/repo-layout.md).  
Design: [docs/backend-design.md](docs/backend-design.md).  
Admin login: [docs/admin-auth.md](docs/admin-auth.md).  
Backend functions: [docs/backend-functions.md](docs/backend-functions.md).

## Run locally

```bash
docker compose up -d postgres redis
cp backend/.env.example backend/.env
set -a && source backend/.env && set +a
make -C backend run
```

API: http://localhost:8080/healthz  
Public Swagger: http://localhost:8080/v1/docs  
Admin Swagger: http://localhost:8080/v1/admin/docs

Or API + admin panel + Postgres + Redis: `docker compose up --build`.

API: http://localhost:8080/healthz  
Admin panel: http://localhost:5175 (proxies `/v1` to the API so the login cookie works)

Frontends (after `npm install` at repo root):

| App | Command | URL |
| --- | --- | --- |
| Mini App | `npm run dev:miniapp` | http://localhost:5173 |
| Web | `npm run dev:web` | http://localhost:5174 |
| Admin | `npm run dev:admin` | http://localhost:5175 |

## Backend (phase 1)

See [backend/README.md](backend/README.md). Stack: Go 1.22+, PostgreSQL 16, Redis 7 optional.

Tests: `make test` (runs `go test ./...` in `backend/`).
