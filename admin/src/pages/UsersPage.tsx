import { FormEvent, useEffect, useState } from "react";
import { AuthError, LedgerEntry, Player, Principal, adminJSON } from "../api";
import { Action, can, denyReason, maxAmount } from "../can";
import { formatDong, formatWhen, looksLikeUUID } from "../format";

type Props = {
  me: Principal;
  onAuthLost: () => void;
  initialUserId?: string;
  onOpenRound: (roundId: string) => void;
};

export function UsersPage({ me, onAuthLost, initialUserId, onOpenRound }: Props) {
  const [query, setQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [results, setResults] = useState<Player[]>([]);
  const [listCursor, setListCursor] = useState("");
  const [player, setPlayer] = useState<Player | null>(null);
  const [ledger, setLedger] = useState<LedgerEntry[]>([]);
  const [ledgerFilter, setLedgerFilter] = useState("");
  const [nextCursor, setNextCursor] = useState("");
  const [hasMore, setHasMore] = useState(false);
  const [amount, setAmount] = useState("100000");
  const [note, setNote] = useState("");
  const [lastRequestId, setLastRequestId] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const amountN = Number(amount);
  const canRead = can(me, Action.UserRead);
  const canLedger = can(me, Action.LedgerRead);
  const canLock = can(me, Action.UserLock);
  const canUnlock = can(me, Action.UserUnlock);
  const canCredit = can(me, Action.WalletCredit, { amount: amountN });
  const canDebit = can(me, Action.WalletDebit, { amount: amountN });
  const showWallet = can(me, Action.WalletCredit, { amount: 1 }) || can(me, Action.WalletDebit, { amount: 1 });

  async function catchAuth<T>(fn: () => Promise<T>): Promise<T | undefined> {
    try {
      return await fn();
    } catch (err) {
      if (err instanceof AuthError) {
        onAuthLost();
        return undefined;
      }
      throw err;
    }
  }

  async function loadLedger(userId: string, cursor?: string) {
    if (!canLedger) {
      setLedger([]);
      setNextCursor("");
      return;
    }
    const qs = new URLSearchParams({ limit: "25" });
    if (cursor) {
      qs.set("cursor", cursor);
    }
    const body = await adminJSON<{ items: LedgerEntry[]; next_cursor: string }>(
      `/v1/admin/users/${userId}/ledger?${qs.toString()}`,
    );
    const items = body.items ?? [];
    setLedger((prev) => (cursor ? [...prev, ...items] : items));
    setNextCursor(body.next_cursor ?? "");
    setHasMore(items.length >= 25);
  }

  async function openPlayer(found: Player) {
    setPlayer(found);
    setMessage(null);
    setLastRequestId("");
    try {
      await catchAuth(() => loadLedger(found.id));
    } catch (err) {
      setLedger([]);
      setError(err instanceof Error ? err.message : "không tải được sổ cái");
    }
  }

  async function searchList(cursor?: string) {
    const qs = new URLSearchParams({ limit: "25" });
    if (query.trim()) {
      qs.set("q", query.trim());
    }
    if (statusFilter) {
      qs.set("status", statusFilter);
    }
    if (cursor) {
      qs.set("cursor", cursor);
    }
    const body = await adminJSON<{ users: Player[]; next_cursor: string }>(`/v1/admin/users?${qs.toString()}`);
    const users = body.users ?? [];
    setResults((prev) => (cursor ? [...prev, ...users] : users));
    setListCursor(body.next_cursor ?? "");
  }

  async function lookup(e: FormEvent) {
    e.preventDefault();
    if (!canRead) {
      return;
    }
    const q = query.trim();
    setError(null);
    setMessage(null);
    setBusy(true);
    try {
      if (looksLikeUUID(q)) {
        const found = await catchAuth(() => adminJSON<Player>(`/v1/admin/users/${q}`));
        if (!found) {
          return;
        }
        setResults([]);
        setListCursor("");
        await openPlayer(found);
        return;
      }
      if (/^\d+$/.test(q) && q.length >= 5) {
        try {
          const found = await catchAuth(() =>
            adminJSON<Player>(`/v1/admin/users?telegram_user_id=${encodeURIComponent(q)}`),
          );
          if (found && "id" in found && !("users" in (found as object))) {
            setResults([]);
            setListCursor("");
            await openPlayer(found);
            return;
          }
        } catch {
          // fall through to list search
        }
      }
      await catchAuth(() => searchList());
      setPlayer(null);
      setLedger([]);
    } catch (err) {
      setPlayer(null);
      setResults([]);
      setLedger([]);
      setError(err instanceof Error ? err.message : "tra cứu thất bại");
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (!initialUserId || !canRead) {
      return;
    }
    let cancelled = false;
    void (async () => {
      setBusy(true);
      try {
        const found = await catchAuth(() => adminJSON<Player>(`/v1/admin/users/${initialUserId}`));
        if (!cancelled && found) {
          await openPlayer(found);
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "tra cứu thất bại");
        }
      } finally {
        if (!cancelled) {
          setBusy(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialUserId]);

  async function refreshPlayer(id: string) {
    const found = await catchAuth(() => adminJSON<Player>(`/v1/admin/users/${id}`));
    if (found) {
      setPlayer(found);
    }
  }

  async function money(kind: "credit" | "debit") {
    if (!player) {
      return;
    }
    const action = kind === "credit" ? Action.WalletCredit : Action.WalletDebit;
    if (!can(me, action, { amount: amountN })) {
      setError(denyReason(me, action, { amount: amountN }));
      return;
    }
    if (!Number.isInteger(amountN) || amountN <= 0) {
      setError("số tiền phải là số nguyên dương (đồng)");
      return;
    }
    if (!note.trim()) {
      setError("bắt buộc nhập ghi chú khi cộng/trừ");
      return;
    }
    const requestId = crypto.randomUUID();
    const kindLabel = kind === "credit" ? "CỘNG" : "TRỪ";
    const ok = window.confirm(
      [
        kindLabel,
        `Người chơi: ${player.display_name || player.id}`,
        `Số dư trước: ${formatDong(player.balance)}`,
        `Số tiền: ${formatDong(amountN)}`,
        `Ghi chú: ${note.trim()}`,
        `Trần: ${formatDong(maxAmount(me))}`,
        `request_id: ${requestId}`,
      ].join("\n"),
    );
    if (!ok) {
      return;
    }
    setError(null);
    setBusy(true);
    try {
      const body = await catchAuth(() =>
        adminJSON<{ ledger: LedgerEntry; duplicate: boolean }>(`/v1/admin/wallets/${kind}`, {
          method: "POST",
          body: JSON.stringify({
            user_id: player.id,
            amount: amountN,
            request_id: requestId,
            note: note.trim(),
          }),
        }),
      );
      if (!body) {
        return;
      }
      const rid = body.ledger?.request_id || requestId;
      setLastRequestId(rid);
      const dup = body.duplicate ? " (trùng request_id)" : "";
      setMessage(
        `${kind === "credit" ? "Cộng" : "Trừ"} thành công${dup}. balance_after=${formatDong(body.ledger?.balance_after)}`,
      );
      await refreshPlayer(player.id);
      await catchAuth(() => loadLedger(player.id));
    } catch (err) {
      setError(err instanceof Error ? err.message : `${kind === "credit" ? "cộng" : "trừ"} thất bại`);
    } finally {
      setBusy(false);
    }
  }

  async function setStatus(kind: "lock" | "unlock") {
    if (!player) {
      return;
    }
    const action = kind === "lock" ? Action.UserLock : Action.UserUnlock;
    if (!can(me, action)) {
      setError(denyReason(me, action));
      return;
    }
    setError(null);
    setBusy(true);
    try {
      const found = await catchAuth(() =>
        adminJSON<Player>(`/v1/admin/users/${player.id}/${kind}`, {
          method: "POST",
          body: JSON.stringify({ request_id: crypto.randomUUID() }),
        }),
      );
      if (!found) {
        return;
      }
      setPlayer(found);
      setMessage(`Người chơi ${found.status}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : `${kind === "lock" ? "khóa" : "mở khóa"} thất bại`);
    } finally {
      setBusy(false);
    }
  }

  function copyRequestId() {
    if (!lastRequestId) {
      return;
    }
    void navigator.clipboard.writeText(lastRequestId).then(
      () => setMessage(`Đã copy request_id ${lastRequestId}`),
      () => setError("không copy được clipboard"),
    );
  }

  const filteredLedger = ledgerFilter
    ? ledger.filter((row) => {
        if (ledgerFilter === "admin") {
          return row.type.startsWith("admin_");
        }
        if (ledgerFilter === "bet") {
          return row.type.startsWith("bet_");
        }
        return row.type === ledgerFilter;
      })
    : ledger;

  if (!canRead) {
    return (
      <section className="card">
        <h2>Người chơi</h2>
        <p className="err">ABAC: không có quyền user.read</p>
      </section>
    );
  }

  return (
    <section>
      <h2>Người chơi</h2>
      <form onSubmit={lookup} className="card">
        <label>
          Tìm tên hiển thị / Telegram / UUID
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="tên chứa, telegram id, hoặc uuid"
            autoComplete="off"
          />
        </label>
        <label>
          Lọc trạng thái (danh sách)
          <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
            <option value="">Tất cả</option>
            <option value="active">active</option>
            <option value="locked">locked</option>
          </select>
        </label>
        <button type="submit" disabled={busy}>
          Tìm / Tra cứu
        </button>
      </form>

      {results.length > 0 && (
        <div className="card">
          <h3>Kết quả</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Tên</th>
                  <th>Telegram</th>
                  <th>Trạng thái</th>
                  <th>Số dư</th>
                  <th />
                </tr>
              </thead>
              <tbody>
                {results.map((u) => (
                  <tr key={u.id}>
                    <td>{u.display_name || "—"}</td>
                    <td>{u.telegram_user_id}</td>
                    <td>
                      <span className={`badge ${u.status}`}>{u.status}</span>
                    </td>
                    <td>{formatDong(u.balance)}</td>
                    <td>
                      <button
                        type="button"
                        className="secondary"
                        disabled={busy}
                        onClick={() => {
                          void openPlayer(u);
                        }}
                      >
                        Mở
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {listCursor && (
            <button
              type="button"
              className="secondary"
              disabled={busy}
              onClick={() => {
                void (async () => {
                  setBusy(true);
                  try {
                    await catchAuth(() => searchList(listCursor));
                  } catch (err) {
                    setError(err instanceof Error ? err.message : "tải danh sách thất bại");
                  } finally {
                    setBusy(false);
                  }
                })();
              }}
            >
              Tải thêm
            </button>
          )}
        </div>
      )}

      {player && (
        <>
          <div className="card">
            <div className="split">
              <div>
                <h3>{player.display_name || "Người chơi"}</h3>
                <p className="muted">
                  <code>{player.id}</code>
                </p>
              </div>
              <span className={`badge ${player.status}`}>{player.status}</span>
            </div>
            <dl className="facts">
              <dt>Telegram</dt>
              <dd>{player.telegram_user_id}</dd>
              <dt>Số dư</dt>
              <dd className="balance">{formatDong(player.balance)}</dd>
              <dt>Tạo lúc</dt>
              <dd>{formatWhen(player.created_at)}</dd>
            </dl>
            {(canLock || canUnlock) && (
              <div className="row">
                <button
                  type="button"
                  className="secondary"
                  disabled={busy || !canLock || player.status === "locked"}
                  title={!canLock ? denyReason(me, Action.UserLock) : ""}
                  onClick={() => setStatus("lock")}
                >
                  Khóa
                </button>
                <button
                  type="button"
                  className="secondary"
                  disabled={busy || !canUnlock || player.status === "active"}
                  title={!canUnlock ? denyReason(me, Action.UserUnlock) : ""}
                  onClick={() => setStatus("unlock")}
                >
                  Mở khóa
                </button>
              </div>
            )}
          </div>

          {showWallet ? (
            <div className="card">
              <h3>Cộng / Trừ</h3>
              <p className="muted">
                Số dư trước: <strong className="balance">{formatDong(player.balance)}</strong>. Trần{" "}
                {formatDong(maxAmount(me))}. Bắt buộc ghi chú. Mỗi lần gửi dùng <code>request_id</code> mới.
              </p>
              <label>
                Số tiền (đồng)
                <input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="numeric" />
              </label>
              <label>
                Ghi chú (bắt buộc)
                <input value={note} onChange={(e) => setNote(e.target.value)} required />
              </label>
              <div className="row">
                <button
                  type="button"
                  disabled={busy || !canCredit || !note.trim()}
                  title={!canCredit ? denyReason(me, Action.WalletCredit, { amount: amountN }) : ""}
                  onClick={() => money("credit")}
                >
                  Cộng
                </button>
                <button
                  type="button"
                  className="secondary"
                  disabled={busy || !canDebit || !note.trim()}
                  title={!canDebit ? denyReason(me, Action.WalletDebit, { amount: amountN }) : ""}
                  onClick={() => money("debit")}
                >
                  Trừ
                </button>
                {lastRequestId && (
                  <button type="button" className="secondary" onClick={copyRequestId}>
                    Copy request_id
                  </button>
                )}
              </div>
              {lastRequestId && (
                <p className="muted">
                  request_id gần nhất: <code>{lastRequestId}</code>
                </p>
              )}
            </div>
          ) : (
            <p className="muted">Ẩn cộng/trừ ví — ABAC không cho phép wallet.credit hoặc wallet.debit.</p>
          )}

          {canLedger ? (
            <div className="card">
              <h3>Sổ cái</h3>
              <label>
                Lọc trên client
                <select value={ledgerFilter} onChange={(e) => setLedgerFilter(e.target.value)}>
                  <option value="">Tất cả đã tải</option>
                  <option value="admin">admin_*</option>
                  <option value="bet">bet_*</option>
                  <option value="admin_credit">admin_credit</option>
                  <option value="admin_debit">admin_debit</option>
                </select>
              </label>
              {filteredLedger.length === 0 ? (
                <p className="muted">Không có dòng sổ cái.</p>
              ) : (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>Thời điểm</th>
                        <th>Loại</th>
                        <th>Delta</th>
                        <th>Số dư sau</th>
                        <th>Ref / request</th>
                        <th>Ghi chú</th>
                      </tr>
                    </thead>
                    <tbody>
                      {filteredLedger.map((row) => (
                        <tr key={row.id}>
                          <td>{formatWhen(row.created_at)}</td>
                          <td>
                            <code>{row.type}</code>
                          </td>
                          <td className={row.delta < 0 ? "neg" : "pos"}>{formatDong(row.delta)}</td>
                          <td>{formatDong(row.balance_after)}</td>
                          <td>
                            {row.type.startsWith("bet_") && row.round_id ? (
                              <button type="button" className="linkish" onClick={() => onOpenRound(row.round_id!)}>
                                ván {row.round_id.slice(0, 8)}…
                              </button>
                            ) : row.type.startsWith("admin_") ? (
                              <code title={row.request_id}>{row.request_id?.slice(0, 8)}…</code>
                            ) : (
                              <code title={row.ref_id}>{row.ref_id?.slice(0, 8) || "—"}</code>
                            )}
                          </td>
                          <td>{row.note || "—"}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              {hasMore && nextCursor && (
                <button
                  type="button"
                  className="secondary"
                  disabled={busy}
                  onClick={() => {
                    void (async () => {
                      try {
                        await catchAuth(() => loadLedger(player.id, nextCursor));
                      } catch (err) {
                        setError(err instanceof Error ? err.message : "không tải được sổ cái");
                      }
                    })();
                  }}
                >
                  Tải thêm
                </button>
              )}
            </div>
          ) : (
            <p className="muted">Ẩn sổ cái — ABAC không cho phép ledger.read.</p>
          )}
        </>
      )}

      {message && <p className="ok">{message}</p>}
      {error && <p className="err">{error}</p>}
    </section>
  );
}
