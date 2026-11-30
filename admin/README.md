# admin

Operations panel for the casino backend. Uses `X-Admin-Key` against `/v1/admin`.

```bash
cp .env.example .env
npm install   # from repo root
npm run dev -w admin
```

Opens http://localhost:5175. Backend must be on `VITE_API_URL` (default `http://localhost:8080`).
