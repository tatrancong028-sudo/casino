import { FormEvent, useState } from "react";
import { adminFetch, apiURL, getAdminKey, setAdminKey } from "./api";

type User = {
  id: string;
  telegram_user_id: number;
  display_name: string;
  status: string;
  balance: number;
};

type Principal = {
  id: string;
  name: string;
  status: string;
  attrs: Record<string, unknown>;
};

export function App() {
  const [key, setKey] = useState(getAdminKey);
  const [me, setMe] = useState<Principal | null>(null);
  const [telegramId, setTelegramId] = useState("");
  const [user, setUser] = useState<User | null>(null);
  const [amount, setAmount] = useState("100000");
  const [note, setNote] = useState("");
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function loadMe() {
    const res = await adminFetch("/v1/admin/me");
    const body = await res.json();
    if (!res.ok) {
      setMe(null);
      setError(body.error?.message ?? res.statusText);
      return;
    }
    setMe(body);
    setError(null);
  }

  async function saveKey(e: FormEvent) {
    e.preventDefault();
    setAdminKey(key);
    setMessage("Saved admin key locally.");
    await loadMe();
  }

  async function lookup(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setMessage(null);
    const res = await adminFetch(`/v1/admin/users?telegram_user_id=${encodeURIComponent(telegramId)}`);
    const body = await res.json();
    if (!res.ok) {
      setUser(null);
      setError(body.error?.message ?? res.statusText);
      return;
    }
    setUser(body);
  }

  async function money(kind: "credit" | "debit") {
    if (!user) {
      return;
    }
    setError(null);
    const res = await adminFetch(`/v1/admin/wallets/${kind}`, {
      method: "POST",
      body: JSON.stringify({
        user_id: user.id,
        amount: Number(amount),
        request_id: crypto.randomUUID(),
        note,
      }),
    });
    const body = await res.json();
    if (!res.ok) {
      setError(body.error?.message ?? res.statusText);
      return;
    }
    setMessage(`${kind} ok. balance_after=${body.ledger?.balance_after}`);
    const fresh = await adminFetch(`/v1/admin/users/${user.id}`);
    if (fresh.ok) {
      setUser(await fresh.json());
    }
  }

  return (
    <main>
      <h1>Admin</h1>
      <p className="muted">
        ABAC admin panel (<code>X-Admin-Key</code>). API: {apiURL()}. Swagger:{" "}
        <a href={`${apiURL()}/v1/admin/docs`}>/v1/admin/docs</a>
      </p>
      {me && (
        <p className="ok">
          {me.name} · {String(me.attrs.department ?? "")} · clearance {String(me.attrs.clearance ?? "")} ·
          max {String(me.attrs.max_amount ?? "")}
        </p>
      )}

      <form onSubmit={saveKey} className="card">
        <label>
          Admin API key
          <input value={key} onChange={(e) => setKey(e.target.value)} type="password" autoComplete="off" />
        </label>
        <button type="submit">Save key</button>
      </form>

      <form onSubmit={lookup} className="card">
        <label>
          Telegram user id
          <input value={telegramId} onChange={(e) => setTelegramId(e.target.value)} inputMode="numeric" />
        </label>
        <button type="submit">Lookup</button>
      </form>

      {user && (
        <section className="card">
          <h2>{user.display_name}</h2>
          <p>
            {user.id} · tg {user.telegram_user_id} · {user.status} · balance {user.balance}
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
            <button type="button" onClick={() => money("credit")}>
              Credit
            </button>
            <button type="button" className="secondary" onClick={() => money("debit")}>
              Debit
            </button>
          </div>
        </section>
      )}

      {message && <p className="ok">{message}</p>}
      {error && <p className="err">{error}</p>}
    </main>
  );
}
