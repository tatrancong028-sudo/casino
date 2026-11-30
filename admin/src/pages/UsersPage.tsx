import { FormEvent, useState } from "react";
import { AuthError, LedgerEntry, Player, Principal, adminJSON } from "../api";
import { Action, can, denyReason, maxAmount } from "../can";
import { formatDong, formatWhen, looksLikeUUID } from "../format";

type Props = {
  me: Principal;
  onAuthLost: () => void;
};

export function UsersPage({ me, onAuthLost }: Props) {
  const [query, setQuery] = useState("");
  const [player, setPlayer] = useState<Player | null>(null);
  const [ledger, setLedger] = useState<LedgerEntry[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [hasMore, setHasMore] = useState(false);
  const [amount, setAmount] = useState("100000");
  const [note, setNote] = useState("");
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
      const path = looksLikeUUID(q)
        ? `/v1/admin/users/${q}`
        : `/v1/admin/users?telegram_user_id=${encodeURIComponent(q)}`;
      const found = await catchAuth(() => adminJSON<Player>(path));
      if (!found) {
        return;
      }
      setPlayer(found);
      try {
        await catchAuth(() => loadLedger(found.id));
      } catch (err) {
        setLedger([]);
        setError(err instanceof Error ? err.message : "ledger failed");
      }
    } catch (err) {
      setPlayer(null);
      setLedger([]);
      setError(err instanceof Error ? err.message : "lookup failed");
    } finally {
      setBusy(false);
    }
  }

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
      setError("amount must be a positive integer (đồng)");
      return;
    }
    if (!window.confirm(`${kind} ${formatDong(amountN)} for ${player.display_name || player.id}?`)) {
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
            request_id: crypto.randomUUID(),
            note,
          }),
        }),
      );
      if (!body) {
        return;
      }
      const dup = body.duplicate ? " (duplicate request_id)" : "";
      setMessage(`${kind} ok${dup}. balance_after=${formatDong(body.ledger?.balance_after)}`);
      await refreshPlayer(player.id);
      await catchAuth(() => loadLedger(player.id));
    } catch (err) {
      setError(err instanceof Error ? err.message : `${kind} failed`);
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
      setMessage(`User ${found.status}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : `${kind} failed`);
    } finally {
      setBusy(false);
    }
  }

  if (!canRead) {
    return (
      <section className="card">
        <h2>Players</h2>
        <p className="err">ABAC: no permit for user.read</p>
      </section>
    );
  }

  return (
    <section>
      <h2>Players</h2>
      <form onSubmit={lookup} className="card">
        <label>
          Telegram user id or player UUID
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="e.g. 123456789 or uuid"
            autoComplete="off"
          />
        </label>
        <button type="submit" disabled={busy || !query.trim()}>
          Lookup
        </button>
      </form>

      {player && (
        <>
          <div className="card">
            <div className="split">
              <div>
                <h3>{player.display_name || "Player"}</h3>
                <p className="muted">
                  <code>{player.id}</code>
                </p>
              </div>
              <span className={`badge ${player.status}`}>{player.status}</span>
            </div>
            <dl className="facts">
              <dt>Telegram</dt>
              <dd>{player.telegram_user_id}</dd>
              <dt>Balance</dt>
              <dd className="balance">{formatDong(player.balance)}</dd>
              <dt>Created</dt>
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
                  Lock
                </button>
                <button
                  type="button"
                  className="secondary"
                  disabled={busy || !canUnlock || player.status === "active"}
                  title={!canUnlock ? denyReason(me, Action.UserUnlock) : ""}
                  onClick={() => setStatus("unlock")}
                >
                  Unlock
                </button>
              </div>
            )}
          </div>

          {showWallet ? (
            <div className="card">
              <h3>Credit / debit</h3>
              <p className="muted">
                Amount is integer đồng. Your ABAC ceiling is {formatDong(maxAmount(me))}. Each request uses a new{" "}
                <code>request_id</code>.
              </p>
              <label>
                Amount (đồng)
                <input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="numeric" />
              </label>
              <label>
                Note
                <input value={note} onChange={(e) => setNote(e.target.value)} />
              </label>
              <div className="row">
                <button
                  type="button"
                  disabled={busy || !canCredit}
                  title={!canCredit ? denyReason(me, Action.WalletCredit, { amount: amountN }) : ""}
                  onClick={() => money("credit")}
                >
                  Credit
                </button>
                <button
                  type="button"
                  className="secondary"
                  disabled={busy || !canDebit}
                  title={!canDebit ? denyReason(me, Action.WalletDebit, { amount: amountN }) : ""}
                  onClick={() => money("debit")}
                >
                  Debit
                </button>
              </div>
            </div>
          ) : (
            <p className="muted">Wallet credit/debit hidden — ABAC does not permit wallet.credit or wallet.debit.</p>
          )}

          {canLedger ? (
            <div className="card">
              <h3>Ledger</h3>
              {ledger.length === 0 ? (
                <p className="muted">No ledger rows.</p>
              ) : (
                <div className="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>When</th>
                        <th>Type</th>
                        <th>Delta</th>
                        <th>Balance after</th>
                        <th>Note</th>
                      </tr>
                    </thead>
                    <tbody>
                      {ledger.map((row) => (
                        <tr key={row.id}>
                          <td>{formatWhen(row.created_at)}</td>
                          <td>
                            <code>{row.type}</code>
                          </td>
                          <td className={row.delta < 0 ? "neg" : "pos"}>{formatDong(row.delta)}</td>
                          <td>{formatDong(row.balance_after)}</td>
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
                        setError(err instanceof Error ? err.message : "ledger failed");
                      }
                    })();
                  }}
                >
                  Load more
                </button>
              )}
            </div>
          ) : (
            <p className="muted">Ledger hidden — ABAC does not permit ledger.read.</p>
          )}
        </>
      )}

      {message && <p className="ok">{message}</p>}
      {error && <p className="err">{error}</p>}
    </section>
  );
}
