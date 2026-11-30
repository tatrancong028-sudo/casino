# Function backend cần có (giai đoạn 1)

Nguồn sự thật: thiết kế backend đã chốt (review 2026-11-30). Tài liệu này liệt kê **function nghiệp vụ** backend phải có — không phải mọi hàm Go nội bộ. Code Go nằm trong `backend/`.

Một binary Go. Client (React + PixiJS Mini App) chỉ gửi ý định; server chốt RNG, payout, sổ cái. **Không** nạp/rút. Đơn vị tiền: `BIGINT`, 1 = 1 đồng hiển thị.

Trạng thái: mọi function trong phạm vi giai đoạn 1 đã có trên nhánh `cursor/casino-backend-phase1-7d3b` ([PR #1](https://github.com/tatrancong028-sudo/casino/pull/1)). OpenAPI/Swagger là bổ sung vận hành, không đổi luật game.

---

## 1. HTTP public — Mini App

Prefix `/v1`. JWT `Authorization: Bearer`, trừ login và trang docs. Không có endpoint cộng tiền cho user.

| Function | Method / path | Auth | Việc | Input chính | Output |
| --- | --- | --- | --- | --- | --- |
| Health | `GET /healthz` | không | Ping Postgres, liveness | — | `{ status: "ok" }` hoặc 503 |
| Public docs | `GET /v1/docs` | không | Swagger UI public | — | HTML |
| Public spec | `GET /v1/openapi.yaml` | không | OpenAPI 3 public | — | YAML |
| Login Telegram | `POST /v1/auth/telegram` | không | Verify `initData` HMAC-SHA256, `auth_date` ≤ 24h; upsert user; cấp JWT HS256 12h | `{ initData }` | `{ token, user }` (`user_id`, `tg_id` trong claim) |
| Hồ sơ + số dư | `GET /v1/me` | JWT | User hiện tại + balance | — | `{ id, telegram_user_id, display_name, status, balance, created_at }` |
| Sổ cái của tôi | `GET /v1/me/ledger` | JWT | Lịch sử ví, chỉ của chính mình | `?cursor=&limit=` | `{ items, next_cursor }` |
| Danh sách phòng | `GET /v1/rooms` | JWT | Phòng `open` + snapshot vòng (phase, pot, markets) | — | `{ rooms }` |
| Lịch sử ván / cầu | `GET /v1/rooms/{id}/rounds` | JWT | Round đã chạy (cầu tài xỉu, …) | `?limit=` | `{ rounds }` |
| Slot spin | `POST /v1/games/slot/spin` | JWT | Hold stake → RNG 5×3 → settle trong 1 transaction | `{ client_bet_id, stake, lines }` | `{ round_id, bet, balance, reels, paylines, payout, seed_id }` |
| WebSocket | `GET /v1/ws` | JWT query `token` | Nâng cấp WS phòng bàn | `?token=` | socket |

Slot: min 1000 / max 100000, tối đa 5 line, RTP mục tiêu 94% (`rtp_bps=9400`), không rake. Retry cùng `client_bet_id` trả kết quả cũ.

---

## 2. HTTP admin — panel / operations

Prefix `/v1/admin`. Nhân sự nằm ở bảng `admins` (không chung `users`). Đăng nhập browser `POST /v1/admin/auth/login` → JWT `typ=admin` 12h + cookie HttpOnly `admin_session`. API nhận Bearer hoặc cookie. JWT người chơi bị từ chối. Phân quyền **ABAC**: subject (`department`, `clearance`, `max_amount`) + action + resource; policy deny-overrides, mặc định deny. 401 sai mật khẩu / token; 403 policy từ chối. Mọi lệnh ví bắt buộc `request_id` (UUID). `amount` luôn dương.

| Function | Method / path | Việc | Input | Ghi chú |
| --- | --- | --- | --- | --- |
| Admin docs | `GET /v1/admin/docs` | Swagger UI | — | Không cần login |
| Admin spec | `GET /v1/admin/openapi.yaml` | OpenAPI 3 | — | Không cần login |
| Login | `POST /v1/admin/auth/login` | Username/password → JWT + cookie | `{ username, password }` | Không auth |
| Logout | `POST /v1/admin/auth/logout` | Xóa cookie | — | Không auth |
| Principal | `GET /v1/admin/me` | Subject + attrs | — | `admin.read` |
| Policies | `GET /v1/admin/policies` | Danh sách policy ABAC | — | `admin.read` |
| List admins | `GET /v1/admin/admins` | Principal, không trả password | — | `admin.manage` (clearance=full) |
| Tạo admin | `POST /v1/admin/admins` | Tạo staff, bcrypt password | `{ username, password, display_name, attrs }` | `admin.manage` |
| Cộng tiền | `POST /v1/admin/wallets/credit` | `delta = +amount`, ledger `admin_credit` | `{ user_id, amount, request_id, note }` | `wallet.credit`; amount ≤ `max_amount`; 400 nếu `amount≤0`; 200 nếu trùng `request_id` |
| Trừ tiền | `POST /v1/admin/wallets/debit` | `delta = -amount`, ledger `admin_debit` | `{ user_id, amount, request_id, note }` | `wallet.debit`; 409 nếu không đủ; admin debit được user `locked` |
| Tra user theo id | `GET /v1/admin/users/{id}` | User + balance | path id | |
| Tìm theo Telegram | `GET /v1/admin/users?telegram_user_id=` | Tra cứu | query int64 | |
| Khóa user | `POST /v1/admin/users/{id}/lock` | `status=locked` | `{ request_id }` | Từ chối bet mới / spin; admin vẫn debit được |
| Mở khóa | `POST /v1/admin/users/{id}/unlock` | `status=active` | `{ request_id }` | |
| Ledger user | `GET /v1/admin/users/{id}/ledger` | Toàn bộ sổ cái user | `?cursor=&limit=` | |
| Chi tiết ván | `GET /v1/admin/rounds/{id}` | Result + danh sách bets | path round id | |

Sau credit/debit, nếu user đang online WS: server gửi event `balance`.

---

## 3. WebSocket — phòng bàn

URL: `GET /v1/ws?token=JWT`. Envelope `{ type, payload }`. Một connection = một user. Join tối đa **1 phòng**. Bet chỉ khi đã join. Lỗi cược **không** đóng socket. Slot không đi WS.

### Client → server

| Function | `type` | Payload | Việc |
| --- | --- | --- | --- |
| Vào phòng | `join` | `{ room_id }` | Rời phòng cũ nếu có; nhận `room_state` |
| Rời phòng | `leave` | `{ room_id }` | Bỏ subscribe |
| Đặt cược | `bet` | `{ room_id, client_bet_id, market, stake }` | Hold stake trong phase `betting`; idempotent theo `client_bet_id` |
| Heartbeat | `ping` | `{}` | Giữ kết nối |

### Server → client

| Function | `type` | Khi |
| --- | --- | --- |
| Snapshot login | `hello` | Vừa connect: balance, room hiện tại |
| Trạng thái phòng | `room_state` | round_id, seq, phase, `betting_closes_at`, pot theo market |
| Cược OK | `bet_accepted` | Echo bet + balance mới |
| Cược từ chối | `bet_rejected` | Không đóng socket |
| Mở vòng | `round_open` | Round mới, phase betting |
| Khóa + kết quả | `round_locked` | `result` (dice/cards/discs). **Client mới được animate sau event này** |
| Thanh toán | `round_settled` | Payout của mình + balance |
| Số dư đẩy | `balance` | Sau admin credit/debit khi user online |
| Pong | `pong` | Trả `ping` |
| Lỗi khung | `error` | `rate_limited`, `invalid_payload`, `room_closed`, … |

Mã `bet_rejected`:

| Code | Nghĩa |
| --- | --- |
| `insufficient_funds` | Không đủ số dư |
| `phase_locked` | Ngoài cửa betting / phòng không open |
| `user_locked` | Admin đã khóa |
| `stake_out_of_range` | Ngoài min/max phòng |
| `duplicate` | `client_bet_id` đã dùng (có thể trả cược cũ) |
| `unknown_market` | Market không thuộc game |
| `not_joined` | Chưa `join` |

Giới hạn: ~20 message/s mỗi user.

---

## 4. Function domain nội bộ (bắt buộc, không phải REST)

Đây là phần server phải làm dù không có HTTP riêng.

### 4.1 Auth

| Function | Việc |
| --- | --- |
| Verify Telegram `initData` | HMAC-SHA256 theo Bot API, constant-time; không tin object `user` từ client |
| Ký / parse JWT người chơi | HS256, TTL 12h, claim `user_id` + `tg_id` |
| Login admin | bcrypt `admins.password_hash`; JWT `admin_id` + `username` + `typ=admin` |
| Cookie session | HttpOnly `admin_session`, SameSite=Lax |

### 4.2 Ví + sổ cái

Mọi thay đổi số dư **một transaction Postgres**: `SELECT wallet FOR UPDATE` → insert `ledger_entries` → `UPDATE wallets.balance/version`. Không `UPDATE balance` không có ledger.

| Function | Ledger `type` | Delta | Ghi chú |
| --- | --- | --- | --- |
| Admin credit | `admin_credit` | `+amount` | Idempotent `request_id` |
| Admin debit | `admin_debit` | `-amount` | Không âm; fail 409 |
| Hold cược | `bet_hold` | `-stake` | Chỉ user `active`; phase betting |
| Trả thắng | `bet_win` | `+payout` | Payout gồm vốn nếu thắng |
| Hoàn | `bet_refund` | `+stake` | Round void / push |

Idempotent: unique `ledger_entries.request_id`; unique `(user_id, client_bet_id)` trên `bets`.

Công thức rake (tài xỉu, xóc đĩa, `rake_bps=200`):

`stake + floor((gross - stake) * (10000 - rake_bps) / 10000)`

Hòa/push hoàn đủ stake. Thua: payout 0.

### 4.3 Vòng phòng (tài xỉu, baccarat, xóc đĩa)

Một goroutine mỗi `room_id` đang `open`. Slot **không** dùng vòng này.

| Function | Việc |
| --- | --- |
| Tạo round | `seq+1`, phase `betting`, `betting_closes_at = now + BET_SECONDS` |
| Broadcast `round_open` | Client hiện cửa cược |
| Nhận bet | Đến hết giờ; cộng dồn stake cùng market cùng user trong round |
| Khóa vòng | phase `locked`; RNG CSPRNG (`crypto/rand`); ghi `rounds.result` |
| Broadcast `round_locked` | Client animate |
| Settle | Từng bet held → won/lost/refund; ledger; `round_settled` |
| Nghỉ | `INTERMISSION_SECONDS` rồi loop |
| Snapshot phòng | Cho HTTP `/rooms` và WS `join` |
| Recover lúc boot | Round `locked` chưa settled → settle lại. Round `betting` quá hạn → lock + RNG + settle |

Thời gian (config JSONB phòng):

| Game | Betting | Intermission |
| --- | --- | --- |
| Tài xỉu | 30s | 5s |
| Baccarat | 25s | 8s |
| Xóc đĩa | 30s | 5s |

### 4.4 Game module (contract thêm game mới)

Mỗi game bàn implement:

```go
Markets() []Market
Play(rng *rand.Rand, cfg json.RawMessage) Result
Settle(result Result, bet Bet) Payout  // Amount gồm vốn nếu thắng
```

Thêm game đặt cược = package mới + row `rooms`. Không cần HTTP mới nếu đi WS.

| Game | Markets giai đoạn 1 | RNG | Payout | Rake / commission |
| --- | --- | --- | --- | --- |
| Tài xỉu | `tai`, `xiu` | 3 xúc xắc 1–6 | 1:1; triple tính theo tổng (3=xỉu, 18=tài); không hòa; chưa có market `triple` | 2% tiền thắng |
| Baccarat | `player`, `banker`, `tie` | 8 dek logic, **mỗi round CSPRNG**, không persist shoe | player 1:1; banker 1:1−5% floor; tie 8:1; `tie_push=true` | rake 0% |
| Xóc đĩa | `chan`, `le` (+ optional `red_0`…`red_4` trong config) | 4 bit 0/1 | chẵn/lẻ 1:1 | 2% tiền thắng |
| Slot | HTTP spin, không market phòng | 5 reel × 3 hàng × 5 line, trọng số symbol | paytable | 0% rake; biên từ RTP 94% |

Phòng seed: `taixiu:lobby`, `baccarat:lobby`, `xocdia:lobby`, `slot:http`.

### 4.5 User / phòng / persistence

| Function | Việc |
| --- | --- |
| Upsert user Telegram | Theo `telegram_user_id`; tạo ví 0 đồng |
| Đọc user / ví | Optimistic lock `wallets.version` |
| List/get room | Status `open`/`closed`; config min/max bet |
| Insert/list bet | Một user một market một round = một hàng, stake cộng dồn |
| Presence Redis | `room:{id}:presence` SET + TTL; **không** phải sổ cái |
| Rate limit | WS 20 msg/s (in-memory; Redis sẵn sàng khi >1 node) |

Redis **không bắt buộc** cho correctness giai đoạn 1. Redis chết: phòng vẫn chạy trên Postgres; presence mất, user `join` lại.

---

## 5. Khôi phục (function bắt buộc khi crash)

| Sự cố | Function xử lý |
| --- | --- |
| WS rớt | Reconnect + `join` lại → `room_state` |
| Bet gửi dở | Retry cùng `client_bet_id` |
| Crash lúc hold | Transaction rollback; client retry cùng id |
| Crash lúc settle | Boot: `locked` chưa `settled` → settle tiếp (idempotent bet id) |
| Betting quá hạn khi boot | Lock + RNG + settle |
| Redis chết | Bỏ presence; ledger vẫn Postgres |
| Admin debit trùng | Unique `request_id` → trả ledger cũ |

---

## 6. Ngoài phạm vi — **không** làm giai đoạn 1

Không thiếu function nếu các mục này chưa có:

- Nạp, rút, payment, Telegram Stars, crypto
- KYC, giấy phép, geo-block
- Nakama / Colyseus / microservice tách game
- Admin panel đầy đủ (báo cáo, audit UI) — giai đoạn này chỉ login + tra cứu + cộng trừ
- Multi-currency, hoa hồng agent / rebate
- Chat trong phòng
- Replay animation phía server
- Provably fair / seed công khai / bảng `rng_draws`
- Market `triple` tài xỉu; persist shoe baccarat
- Slot qua WebSocket
- Horizontal scale room (sticky session sau này)

---

## 7. Bảo mật tối thiểu đi kèm function

- HTTPS sau reverse proxy
- CORS chỉ origin Mini App (prod)
- User không đọc ledger người khác
- Stake min/max theo room config
- Không tin timestamp / result / số dư từ client
- Mật khẩu admin / JWT admin / bot token không log
