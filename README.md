# casino

Go API for a Telegram Mini App casino. Server is the source of truth: RNG, ledger, and settlement all run here. There is no deposit or withdraw; admins credit and debit an internal balance.

Phase 1: chi HTTP + WebSocket, Postgres, Telegram `initData` auth, table-game room loops (tài xỉu, baccarat, xóc đĩa), HTTP slot spin.

## Stack

- Go 1.22+ (design target 1.23)
- PostgreSQL 16 (ledger, users, rounds, bets)
- Redis 7 optional (room presence only; rooms keep running if Redis is down)
- [golang-migrate](https://github.com/golang-migrate/migrate) SQL in `migrations/`

One process, two surfaces: public `/v1` (JWT) and admin `/v1/admin` (`X-Admin-Key`).

## Run locally

```bash
docker compose up -d postgres redis
cp .env.example .env
# defaults match compose; override TELEGRAM_BOT_TOKEN / ADMIN_API_KEY / JWT_SECRET
set -a && source .env && set +a
go run ./cmd/api
```

Migrations run on boot. Health: `GET http://localhost:8080/healthz`.

### Auth (Telegram Mini App)

`POST /v1/auth/telegram` with `{ "initData": "<raw Mini App initData>" }`.

To mint valid `initData` against the default bot token:

```bash
go run ./cmd/initdata -id 123456 -name "Test User"
```

Then:

```bash
INIT=$(go run ./cmd/initdata -id 123456 -name "Test User")
curl -s localhost:8080/v1/auth/telegram \
  -H 'content-type: application/json' \
  -d "{\"initData\":\"$INIT\"}"
```

Response: `{ "token", "user" }`. Send `Authorization: Bearer <token>` on HTTP. WebSocket: `GET /v1/ws?token=<JWT>`.

Public OpenAPI (no JWT for the docs page; Try it out uses Bearer):

- Swagger UI: [http://localhost:8080/v1/docs](http://localhost:8080/v1/docs)
- Spec: `GET /v1/openapi.yaml`

### Admin wallet

Amounts are integer đồng (`BIGINT`, 1 = 1 displayed unit). `request_id` is a UUID; repeats return the original ledger row.

```bash
curl -s localhost:8080/v1/admin/wallets/credit \
  -H "X-Admin-Key: $ADMIN_API_KEY" \
  -H 'content-type: application/json' \
  -d '{"user_id":"<uuid>","amount":100000,"request_id":"11111111-1111-1111-1111-111111111111","note":"seed"}'
```

Debit: `POST /v1/admin/wallets/debit` (409 if balance would go negative). Lock/unlock: `POST /v1/admin/users/{id}/lock` and `/unlock`.

Admin OpenAPI (no key required for the docs themselves; Try it out still needs `X-Admin-Key`):

- Swagger UI: [http://localhost:8080/v1/admin/docs](http://localhost:8080/v1/admin/docs)
- Spec: `GET /v1/admin/openapi.yaml`

### Games

Open rooms (seeded): `taixiu:lobby`, `baccarat:lobby`, `xocdia:lobby`.

WebSocket envelope `{ "type", "payload" }`:

- client: `join` `{room_id}`, `leave`, `bet` `{room_id, client_bet_id, market, stake}`, `ping`
- server: `hello`, `room_state`, `bet_accepted`, `bet_rejected`, `round_open`, `round_locked` (result, animate after this), `round_settled`, `balance`

A player may join one live room. Bets are accepted only after `join`, only in `betting`.

Slot is HTTP, not WS:

```bash
curl -s localhost:8080/v1/games/slot/spin \
  -H "Authorization: Bearer $TOKEN" \
  -H 'content-type: application/json' \
  -d '{"client_bet_id":"22222222-2222-2222-2222-222222222222","stake":1000,"lines":5}'
```

Stake min 1000 / max 100000, 5 reels × 3 rows, up to 5 lines. Target RTP 94% via reel weights (`rtp_bps=9400`). No rake on slots.

### House edge (locked)

| Game | Payout | Rake / commission |
| --- | --- | --- |
| Tài xỉu `tai`/`xiu` | 1:1; triples pay by sum (3=xỉu, 18=tài) | 2% of winnings (`rake_bps=200`) |
| Xóc đĩa `chan`/`le` | 1:1 | 2% of winnings |
| Baccarat `player` | 1:1 | 0% rake; tie pushes player/banker |
| Baccarat `banker` | 1:1 minus 5% commission (floor) | 0% rake |
| Baccarat `tie` | 8:1 | 0% rake |
| Slot | paytable | 0% rake; RTP from weights |

Net on raked wins: `stake + floor((gross - stake) * (10000 - rake_bps) / 10000)`.

Round timings: tài xỉu 30s+5s, baccarat 25s+8s, xóc đĩa 30s+5s (room `config` JSONB).

## Env

| Variable | Default | Purpose |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | listen address |
| `DATABASE_URL` | `postgres://casino:casino@localhost:5432/casino?sslmode=disable` | Postgres |
| `REDIS_URL` | `redis://localhost:6379/0` | optional presence |
| `TELEGRAM_BOT_TOKEN` | `dev-telegram-bot-token` | Mini App HMAC |
| `ADMIN_API_KEY` | `dev-admin-api-key` | admin header (not logged) |
| `JWT_SECRET` | `dev-jwt-secret-change-me` | HS256, 12h TTL |
| `CORS_ORIGIN` | `*` | Mini App origin in production |

## Docs

- [Function backend cần có](docs/backend-functions.md) — inventory of public HTTP, admin HTTP, WebSocket, wallet, room loop, and game-module functions for phase 1.

## Layout

```
docs               function inventory + design notes
cmd/api            process entry
cmd/initdata       local initData helper
internal/http      public + admin chi routes (package httpapi), OpenAPI + Swagger UI (`/v1/docs`, `/v1/admin/docs`)
internal/ws        WebSocket hub
internal/auth      Telegram HMAC, JWT
internal/wallet    credit/debit/hold/win/refund
internal/game      room engine + taixiu/baccarat/xocdia/slot
internal/store     pgx
internal/config    env
migrations         golang-migrate SQL
```

## Tests

```bash
go test ./...
```

Game math, Telegram HMAC, JWT, and rake are unit-tested without Postgres. Slot empirical RTP is sampled in `internal/game/slot` (skip with `-short`).
