# admin

Browser operations panel. Staff accounts live in table `admins` and sign in with username/password (`POST /v1/admin/auth/login`). ABAC still uses `department`, `clearance`, `max_amount`. Local bootstrap user: `bootstrap` / `dev-admin-password`.

```bash
cp .env.example .env
npm install   # from repo root
npm run dev -w admin
```

Opens http://localhost:5175. Leave `VITE_API_URL` empty so Vite proxies `/v1` to `:8080` (cookie session works). Backend must be running.

After login, pages call existing `/v1/admin` APIs:

| Page | Hash | APIs |
| --- | --- | --- |
| Players | `#/users` | lookup, balance, ledger, credit/debit, lock/unlock |
| Rounds | `#/rounds` | round + bets |
| Account | `#/me` | `/me`, policies; staff list if `admin.manage` |

ABAC (`department`, `clearance`, `max_amount`) hides nav items and disables buttons the principal cannot use. The API still enforces.

Docker Desktop (from repo root): `docker compose up --build`. The `admin` service is nginx on http://localhost:5175 and proxies `/v1` to `api`.
