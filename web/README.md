# web

Browser client (not Telegram). Player JWT is issued by Mini App `POST /v1/auth/telegram`; paste a token here for local testing.

```bash
cp .env.example .env
npm install   # from repo root
npm run dev -w web
```

Opens http://localhost:5174.
