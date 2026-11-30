# Cấu trúc repo

Bốn package ở thư mục gốc. Giai đoạn 1: **backend** đủ bốn bề mặt API. `admin` là panel operations (login + tra user / sổ cái / cộng trừ / khóa / round). `web` và `miniapp` là khung client, chưa có bàn chơi / slot PixiJS.

```
casino/
  backend/     Go API (chi + WS + Postgres)
  admin/       Panel operations → /v1/admin
  web/         Client trình duyệt
  miniapp/     Telegram Mini App (React + PixiJS)
  docs/        Tài liệu chung
  docker-compose.yml   postgres, redis, api
```

| Package | Port dev | Nói chuyện với backend |
| --- | --- | --- |
| `backend` | `:8080` | nguồn sự thật |
| `miniapp` | `:5173` | JWT từ `initData` |
| `web` | `:5174` | cùng JWT public (paste token local) |
| `admin` | `:5175` | username/password → cookie `admin_session` or Bearer |

Chạy API:

```bash
docker compose up -d postgres redis
make -C backend run
```

Hoặc `docker compose up --build api`.

Chạy client (từ root, sau `npm install`):

```bash
npm run dev:miniapp
npm run dev:web
npm run dev:admin
```

Không gộp shared UI giai đoạn này. Khi bàn React và slot PixiJS ổn định, mới tách `packages/` nếu trùng code.
