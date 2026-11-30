# Admin: bảng riêng, login browser

Nguồn: [backend-design.md](backend-design.md) §5 Admin, cập nhật 2026-11-30.

- Nhân sự admin **không** nằm trong `users` (Telegram). Bảng `admins`: `username`, `password_hash` (bcrypt), `display_name`, `status`, `attrs` (ABAC).
- Panel `admin/` chạy trên browser. Đăng nhập `POST /v1/admin/auth/login` → JWT `typ=admin` 12h + cookie HttpOnly `admin_session`.
- API admin: Bearer hoặc cookie. JWT người chơi bị từ chối.
- ABAC giữ nguyên: `department`, `clearance`, `max_amount`. Attrs load từ DB mỗi request.
- Local bootstrap (chỉ insert nếu chưa có user): `bootstrap` / `finance` / `support` từ env password.
- Panel pages: Players (lookup, balance, ledger, credit/debit, lock/unlock), Rounds, Account. ABAC ẩn/disable nút không có permit.
