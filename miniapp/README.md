# miniapp

Telegram Mini App: React + TypeScript for table games, PixiJS for slots (slot canvas not wired yet). Auth is Telegram `initData` → backend JWT.

```bash
cp .env.example .env
npm install   # from repo root
npm run dev -w miniapp
```

Opens http://localhost:5173. Point the Telegram WebApp URL at this origin in production.

Local initData without Telegram:

```bash
make -C backend initdata
# POST that string to /v1/auth/telegram
```
