# admin

Browser operations panel. Staff accounts live in table `admins` and sign in with username/password (`POST /v1/admin/auth/login`). ABAC still uses `department`, `clearance`, `max_amount`. Local bootstrap user: `bootstrap` / `dev-admin-password`.

```bash
cp .env.example .env
npm install   # from repo root
npm run dev -w admin
```

Opens http://localhost:5175. Leave `VITE_API_URL` empty so Vite proxies `/v1` to `:8080` (cookie session works). Backend must be running.

Docker Desktop (from repo root): `docker compose up --build`. The `admin` service is nginx on http://localhost:5175 and proxies `/v1` to `api`.
