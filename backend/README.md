# backend

Go API for the Telegram Mini App casino. Server is the source of truth: RNG, ledger, and settlement all run here. There is no deposit or withdraw; admins credit and debit an internal balance.

Phase 1: chi HTTP + WebSocket, Postgres, Telegram `initData` auth, table-game room loops (tài xỉu, baccarat, xóc đĩa), HTTP slot spin.

## Run

From the **repo root**:

```bash
docker compose up -d postgres redis
cp backend/.env.example backend/.env
set -a && source backend/.env && set +a
make -C backend run
```

Or `docker compose up --build` (API + admin panel; API talks to compose `postgres` / `redis` hostnames). Admin panel: http://localhost:5175.

Health: `GET http://localhost:8080/healthz`.

Public docs: http://localhost:8080/v1/docs  
Admin docs: http://localhost:8080/v1/admin/docs

Admin staff live in table `admins` (not Telegram `users`). Browser login: `POST /v1/admin/auth/login` with username/password; JWT `typ=admin` plus cookie `admin_session`. ABAC still uses `department`, `clearance`, `max_amount`. Local accounts (from `.env.example`):

| Username env | Default user | Can |
| --- | --- | --- |
| `ADMIN_BOOTSTRAP_USERNAME` / `ADMIN_BOOTSTRAP_PASSWORD` | bootstrap | everything (`clearance=full`) |
| `ADMIN_FINANCE_USERNAME` / `ADMIN_FINANCE_PASSWORD` | finance | credit/debit up to 10_000_000, read |
| `ADMIN_SUPPORT_USERNAME` / `ADMIN_SUPPORT_PASSWORD` | support | lock/unlock/read, no wallet |

Mint local `initData`:

```bash
make -C backend initdata
```

## Tests

```bash
make -C backend test
```

## Layout

```
cmd/api            process entry
cmd/initdata       local initData helper
internal/http      public + admin chi routes, OpenAPI
internal/ws        WebSocket hub
internal/auth      Telegram HMAC, player JWT, admin JWT, bcrypt
internal/wallet    credit/debit/hold/win/refund
internal/game      room engine + taixiu/baccarat/xocdia/slot
internal/store     pgx
internal/config    env
migrations         golang-migrate SQL
```
