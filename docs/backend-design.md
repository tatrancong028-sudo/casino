# Backend casino Telegram Mini App

Thiết kế để review. Quyết định đã chốt: backend tự viết, client React + PixiJS trong Mini App Telegram, không nạp rút, admin cộng trừ số dư.

## 1. Phạm vi

Trong phạm vi:

- Auth người chơi từ Telegram `initData`
- Admin staff: bảng `admins` riêng, login username/password, panel browser
- Ví nội bộ: số dư, khóa khi cược, settle theo kết quả server
- Admin: cộng, trừ, khóa user, xem số dư và lịch sử
- Vòng chơi realtime: tài xỉu, baccarat, xóc đĩa (phòng chung)
- Slot: vòng riêng từng người
- Khung cho game đặt cược mới (cùng contract đặt cược / settle)

Ngoài phạm vi:

- Nạp, rút, payment, Stars, crypto
- KYC, giấy phép, geo-block
- Nakama / Colyseus
- Admin panel đầy đủ (báo cáo, audit UI); giai đoạn này chỉ login + tra cứu + cộng trừ

## 2. Nguyên tắc

1. Server là nguồn sự thật. Client chỉ gửi ý định cược và vẽ animation từ event đã chốt.
2. RNG chỉ chạy trên server, sau khi phòng khóa cược.
3. Mỗi thay đổi số dư là một dòng sổ cái. Không `UPDATE balance` mà không có ledger.
4. Đặt cược và settle idempotent theo `client_bet_id` / `request_id`.
5. Một process game giữ một phòng. Redis chỉ để pub/sub và presence, không phải sổ cái.

## 3. Hình dạng hệ thống

Một binary Go, hai cổng:

| Cổng | Ai gọi | Việc |
| --- | --- | --- |
| HTTP public | Mini App | login, profile, lịch sử, danh sách phòng |
| WebSocket | Mini App | vào phòng, cược, nhận vòng chơi |
| HTTP admin | Admin panel | cộng trừ tiền, khóa user, tra cứu |

Không tách microservice giai đoạn 1. Game module là package trong cùng process.

```
Telegram Mini App
        |
        | HTTPS + WSS
        v
   API Go (chi)
        |
        +-- PostgreSQL   số dư, ledger, ván, cược, user
        +-- Redis        presence phòng, pub/sub nếu scale > 1 node
```

Scale sau này: sticky session theo `room_id` trên WS; HTTP admin/public stateless.

## 4. Công nghệ

| Việc | Chọn | Lý do |
| --- | --- | --- |
| Runtime | Go 1.23 | vòng phòng song song, một binary |
| HTTP | go-chi | router mỏng, middleware rõ |
| WS | nhooyr/websocket | context-native |
| DB | PostgreSQL 16 | ledger, unique constraint cho idempotent |
| Cache / pubsub | Redis 7 | presence, fan-out event phòng khi nhiều node |
| Migrate | golang-migrate | SQL thuần |
| Config | env | `DATABASE_URL`, `REDIS_URL`, `TELEGRAM_BOT_TOKEN`, `ADMIN_BOOTSTRAP_USERNAME`/`PASSWORD` (và support/finance) |
| Tiền | `BIGINT` | không dùng float. **Đã chốt:** 1 = 1 đồng hiển thị |

Một đơn vị trên server = 1 đồng trên client. Không có phần thập phân.

## 5. Auth

### Người chơi

1. Mini App gửi `initData` raw lên `POST /v1/auth/telegram`.
2. Server kiểm HMAC-SHA256 theo Bot API, `auth_date` không quá 24h.
3. Upsert `users` theo `telegram_user_id`.
4. Cấp JWT HS256, TTL 12h, claim: `user_id`, `tg_id`.
5. HTTP: `Authorization: Bearer`. WS: cùng token lúc `connect`.

Không tin `user` object từ client. Chỉ tin sau khi verify hash.

### Admin

Bảng `admins` **tách** khỏi `users` (người chơi Telegram). Admin panel là web trên browser (`admin/`), không dùng Mini App.

1. Đăng nhập `POST /v1/admin/auth/login` với `{ username, password }`.
2. Server kiểm bcrypt trên `admins.password_hash`. User `disabled` hoặc sai mật khẩu → 401 cùng message.
3. Cấp JWT HS256, TTL 12h, claim: `admin_id`, `username`, `typ=admin`. Không dùng JWT người chơi trên admin API.
4. HTTP admin: `Authorization: Bearer` hoặc cookie HttpOnly `admin_session` (SameSite=Lax) cho panel same-origin / Vite proxy.
5. Phân quyền **ABAC** trên principal (attrs JSONB: `department`, `clearance`, `max_amount`), không dựa vào JWT để tin attrs — mỗi request load lại `admins`.
6. Mọi lệnh ví bắt buộc `request_id` (UUID).

Không còn `X-Admin-Key`. Player `users` không đăng nhập được admin panel.

## 6. Mô hình dữ liệu

### `users` (người chơi)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| id | UUID PK | |
| telegram_user_id | BIGINT UNIQUE | |
| display_name | TEXT | |
| status | TEXT | `active` \| `locked` |
| created_at | TIMESTAMPTZ | |

### `admins` (nhân sự panel — không chung bảng với `users`)

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| id | UUID PK | |
| username | TEXT UNIQUE | đăng nhập browser |
| password_hash | TEXT | bcrypt |
| display_name | TEXT | |
| status | TEXT | `active` \| `disabled` |
| attrs | JSONB | ABAC: `department`, `clearance`, `max_amount` |
| created_at | TIMESTAMPTZ | |

### `wallets`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| user_id | UUID PK FK | 1 user 1 ví |
| balance | BIGINT NOT NULL | available, >= 0 |
| version | BIGINT NOT NULL | optimistic lock |

Không cột `locked_balance`. Tiền đang cược nằm ở cược `pending`, chưa settle.

### `ledger_entries`

Mỗi dòng một bút toán. Số dư mới = số dư cũ + `delta`.

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| id | UUID PK | |
| user_id | UUID | |
| delta | BIGINT | dương cộng, âm trừ |
| balance_after | BIGINT | |
| type | TEXT | `admin_credit` `admin_debit` `bet_hold` `bet_win` `bet_refund` |
| ref_type | TEXT | `admin_request` `bet` |
| ref_id | UUID | |
| request_id | UUID UNIQUE | idempotent toàn hệ |
| created_at | TIMESTAMPTZ | |

Unique `(request_id)`. Gọi lại cùng `request_id` trả kết quả cũ, không ghi lần 2.

### `rooms`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| id | TEXT PK | ví dụ `taixiu:lobby` |
| game | TEXT | `taixiu` `baccarat` `xocdia` `slot` |
| status | TEXT | `open` `closed` |
| config | JSONB | min/max bet, payout table, số giây betting/lock |

Slot: mỗi user một “phòng ảo” `slot:{user_id}` hoặc không dùng room, chỉ RPC `spin`. Chọn **RPC spin**, không tạo phòng slot, để đơn giản.

### `rounds`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| id | UUID PK | |
| room_id | TEXT | |
| game | TEXT | |
| seq | BIGINT | tăng theo phòng |
| phase | TEXT | `betting` `locked` `settled` |
| result | JSONB NULL | dice / cards / discs, chỉ ghi khi locked |
| betting_closes_at | TIMESTAMPTZ | |
| created_at | TIMESTAMPTZ | |
| settled_at | TIMESTAMPTZ NULL | |

Unique `(room_id, seq)`.

### `bets`

| Cột | Kiểu | Ghi chú |
| --- | --- | --- |
| id | UUID PK | |
| round_id | UUID | |
| user_id | UUID | |
| client_bet_id | UUID | id do client sinh |
| market | TEXT | `tai` `xiu` `player` `banker` `tie` `chan` `le` … |
| stake | BIGINT | |
| status | TEXT | `held` `won` `lost` `refunded` `void` |
| payout | BIGINT | 0 nếu thua |
| created_at | TIMESTAMPTZ | |

Unique `(user_id, client_bet_id)`. Unique tùy chọn `(round_id, user_id, market)` nếu một market một cược; tài xỉu cho phép cộng dồn stake cùng market trong một round bằng UPDATE `held` (cùng transaction).

**Quyết định đề xuất:** một user một market một round = một hàng, `stake` cộng dồn. Đơn giản cho settle.

## 7. Ví: transaction chuẩn

Mọi thay đổi số dư cùng một transaction Postgres:

```
BEGIN;
SELECT * FROM wallets WHERE user_id = $1 FOR UPDATE;
-- kiểm status user, balance + delta >= 0 (trừ admin_debit cho phép xuống 0, không âm)
INSERT ledger_entries (...);
UPDATE wallets SET balance = balance + $delta, version = version + 1;
COMMIT;
```

`bet_hold`: `delta = -stake` khi nhận cược trong phase `betting`.

`bet_win`: `delta = +payout` (gồm vốn nếu payout đã gồm vốn). **Payout table ghi số trả về ví trước rake**, ví dụ cược 100 thắng 1:1 thì gross 200. Rake mặc định 2% trên **tiền thắng** cho tài xỉu và xóc đĩa, config `rake_bps` (200 = 2%). Baccarat và slot: `rake_bps=0`. Banker thắng trừ commission 5%. Slot không phế; biên lợi từ RTP. Net (game có rake): `stake + floor((gross - stake) * (10000 - rake_bps) / 10000)`. Hòa/push hoàn đủ stake. Thua: payout 0.

`bet_refund`: hoàn `stake` nếu round void.

Admin credit/debit: cùng hàm, `type` khác, `request_id` từ admin.

User `locked`: từ chối bet mới; admin vẫn debit được.

## 8. Vòng phòng (tài xỉu, baccarat, xóc đĩa)

Một goroutine mỗi `room_id` đang `open`.

```
loop:
  tạo round seq+1, phase=betting, betting_closes_at=now+BET_SECONDS
  broadcast round_open
  nhận bet đến hết giờ
  phase=locked
  RNG result, ghi rounds.result
  broadcast round_locked { result }
  settle từng bet, ghi ledger, broadcast round_settled { bets summary }
  sleep INTERMISSION_SECONDS
```

Thời gian đề xuất (config JSONB, sửa không cần deploy):

| Game | Betting | Intermission |
| --- | --- | --- |
| tài xỉu | 30s | 5s |
| baccarat | 25s | 8s |
| xóc đĩa | 30s | 5s |

Client nhận `round_locked` rồi mới chạy animation. Không animation trước result.

Nếu process chết giữa `locked` và `settled`: lúc boot, round `locked` chưa `settled` được settle lại (idempotent theo bet id). Round `betting` quá hạn bị lock + RNG + settle.

### Tài xỉu

- RNG: 3 xúc xắc 1–6, độc lập.
- Tổng 3–10 = xỉu, 11–18 = tài. 3 hoặc 18 có thể config `triple` (nếu có market).
- Market tối thiểu: `tai`, `xiu`. Payout 1:1. Hai cửa cùng lúc: cho phép, tiền độc lập.
- Không hoà. **Đã chốt:** triple tính theo tổng (3 = xỉu, 18 = tài). Giai đoạn 1 chưa có market `triple`.

### Baccarat

- 8 dek, shuffle lúc hết shoe hoặc mỗi round (config). Giai đoạn 1: **mỗi round rút từ CSPRNG**, không shoe, để không phải persist shoe.
- Luật banker/player/tie chuẩn, natural 8/9, rút bài thứ 3 theo bảng.
- Market: `player` 1:1, `banker` 1:1 trừ commission 5% (làm tròn xuống), `tie` 8:1. **Đã chốt:** `tie_push=true` — hòa thì hoàn cửa player/banker, chỉ cửa `tie` ăn.

### Xóc đĩa

- 4 viên, mỗi viên 0 hoặc 1 (trắng/đỏ). RNG 4 bit.
- Chẵn/lẻ theo số đỏ. Market `chan` `le` 1:1. Có thể thêm `red_0`…`red_4` payout riêng trong config.

### Slot

Không phòng. **Đã chốt HTTP** `POST /v1/games/slot/spin`.

1. Hold stake.
2. RNG 5 reel theo trọng số từng symbol (bảng JSON config).
3. Tính line thắng, payout.
4. Settle một transaction: hold + win (hoặc một ledger `bet_hold` rồi `bet_win`).
5. Trả `reels`, `paylines`, `payout` cho client animate.

Bảng symbol và RTP nằm server (`rtp_bps`, **đã chốt 9400 = 94%**). Client không gửi kết quả. Không cắt phế trên win.

## 9. RNG

`crypto/rand` → uniform int. Không `math/rand` cho kết quả tiền.

Ghi `rounds.result` gồm:

```json
{
  "dice": [3, 5, 6],
  "sum": 14,
  "outcome": "tai"
}
```

Slot:

```json
{
  "reels": [["A","K","Q"], ...],
  "seed_id": "uuid"
}
```

`seed_id` là id bản ghi `rng_draws` (optional giai đoạn 2). Giai đoạn 1: result JSON là đủ audit.

## 10. HTTP public

Prefix `/v1`, JWT.

| Method | Path | Việc |
| --- | --- | --- |
| POST | `/auth/telegram` | body `{ "initData": "..." }` → `{ token, user }` |
| GET | `/me` | user + balance |
| GET | `/me/ledger?cursor=` | lịch sử ví |
| GET | `/rooms` | phòng đang mở |
| GET | `/rooms/{id}/rounds?limit=` | lịch sử ván (cầu tài xỉu) |
| POST | `/games/slot/spin` | `{ client_bet_id, stake, lines }` |

Không có endpoint cộng tiền cho user.

## 11. HTTP admin

Prefix `/v1/admin`. Auth: JWT `typ=admin` (Bearer hoặc cookie `admin_session`) sau `POST /auth/login`. ABAC trên attrs. Không `X-Admin-Key`.

| Method | Path | Body | Việc |
| --- | --- | --- | --- |
| POST | `/auth/login` | `{ username, password }` | JWT + cookie |
| POST | `/auth/logout` | | xóa cookie |
| GET | `/me` | | principal + attrs |
| GET | `/policies` | | ABAC policies |
| GET | `/admins` | | list staff |
| POST | `/admins` | `{ username, password, display_name, attrs }` | tạo staff |
| POST | `/wallets/credit` | `{ user_id, amount, request_id, note }` | cộng |
| POST | `/wallets/debit` | `{ user_id, amount, request_id, note }` | trừ, fail nếu không đủ |
| GET | `/users/{id}` | | user + balance |
| GET | `/users?telegram_user_id=` | | tìm |
| POST | `/users/{id}/lock` | `{ request_id }` | status=locked |
| POST | `/users/{id}/unlock` | `{ request_id }` | |
| GET | `/users/{id}/ledger` | | |
| GET | `/rounds/{id}` | | result + bets |

`amount` luôn dương. Credit `delta=+amount`, debit `delta=-amount`.

400 nếu `amount<=0`. 409 nếu debit vượt số dư. 200 nếu `request_id` trùng (trả ledger cũ).

## 12. WebSocket

URL: `/v1/ws?token=JWT`

Client → server:

| Type | Payload |
| --- | --- |
| `join` | `{ room_id }` |
| `leave` | `{ room_id }` |
| `bet` | `{ room_id, client_bet_id, market, stake }` |
| `ping` | `{}` |

Server → client:

| Type | Khi |
| --- | --- |
| `hello` | snapshot: balance, room hiện tại nếu có |
| `room_state` | round_id, seq, phase, closes_at, total_pot theo market |
| `bet_accepted` | echo bet + balance |
| `bet_rejected` | code: `insufficient_funds` `phase_locked` `user_locked` `stake_out_of_range` `duplicate` |
| `round_open` | round mới |
| `round_locked` | result (để animate) |
| `round_settled` | payout của mình + balance |
| `balance` | sau admin credit/debit nếu user đang online |

Một connection một user. **Đã chốt:** join tối đa 1 phòng. Bet chỉ khi đã join.

Lỗi cược không đóng socket.

## 13. Redis

Giai đoạn 1 một node: Redis không bắt buộc cho correctness. Dùng cho:

- `room:{id}:presence` SET user_id, TTL heartbeat
- Pub/sub `room:{id}` nếu sau này >1 node
- Rate limit `bet:{user_id}` (ví dụ 20 msg/s)

Sổ cái không bao giờ ghi Redis trước Postgres.

## 14. Package Go

```
cmd/api/main.go
internal/http        public + admin
internal/ws
internal/auth        telegram HMAC, JWT
internal/wallet      credit/debit/hold/settle
internal/game
  taixiu/
  baccarat/
  xocdia/
  slot/
  engine.go          room loop
internal/store       pgx
internal/config
```

`engine` gọi `game.Module`:

```go
type Module interface {
    Markets() []Market
    Play(rng *rand.Rand, cfg json.RawMessage) Result
    Settle(result Result, bet Bet) Payout // Payout.Amount gồm vốn nếu thắng
}
```

Thêm game đặt cược khác = thêm package implement `Module` + row `rooms`.

## 15. Lỗi và khôi phục

| Sự cố | Xử lý |
| --- | --- |
| WS rớt | reconnect, `join` lại, nhận `room_state` |
| Bet đang gửi thì disconnect | `client_bet_id` idempotent, khi reconnect xem ledger/bets |
| API crash lúc hold | transaction rollback, client retry cùng id |
| Crash lúc settle | boot: round locked chưa settled → settle tiếp |
| Redis chết | phòng vẫn chạy trên Postgres; presence mất, user join lại |
| Admin debit trùng | unique `request_id` |

## 16. Bảo mật tối thiểu

- HTTPS sau reverse proxy.
- Verify Telegram hash constant-time.
- Mật khẩu admin, JWT admin, bot token không log.
- User không đọc ledger người khác.
- Giới hạn stake min/max theo room config.
- Không tin timestamp / result từ client.
- CORS chỉ origin Mini App.

## 17. Việc không làm giai đoạn 1

- Multi-currency
- Commission agent / rebate
- Chat trong phòng
- Replay animation server-side
- Provably fair / seed công khai
- Horizontal scale room (một node đủ đến khi đo được)

## 18. Điểm đã chốt (review)

1. Go một binary.
2. Triple tài xỉu tính theo tổng.
3. Baccarat `tie_push=true`.
4. Slot HTTP `POST /spin`, RTP 94%, không phế.
5. Một user một phòng.
6. 1 = 1 đồng hiển thị.
7. Rake 2% tiền thắng: tài xỉu, xóc đĩa. Baccarat 0% + banker 5%. Slot 0%.
8. Payout: tai/xiu/chan/le 1:1; player 1:1; banker 1:1−5%; tie 8:1.
9. Slot 5 reel, 3 hàng, 5 line; min 1000 max 100000.
10. Giây: TX 30+5, baccarat 25+8, xóc đĩa 30+5.
11. WS envelope `{ type, payload }`; slot không đi WS.
