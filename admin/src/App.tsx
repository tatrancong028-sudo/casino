import { FormEvent, useEffect, useState } from "react";
import { Principal, adminFetch, apiURL, login, logout } from "./api";

type User = {
  id: string;
  telegram_user_id: number;
  display_name: string;
  status: string;
  balance: number;
};

export function App() {
  const [username, setUsername] = useState("bootstrap");
  const [password, setPassword] = useState("");
  const [me, setMe] = useState<Principal | null>(null);
  const [telegramId, setTelegramId] = useState("");
  const [user, setUser] = useState<User | null>(null);
  const [amount, setAmount] = useState("100000");
  const [note, setNote] = useState("");
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function loadMe() {
    const res = await adminFetch("/v1/admin/me");
    if (!res.ok) {
      setMe(null);
      return;
    }
    setMe(await res.json());
  }

  useEffect(() => {
    void loadMe();
  }, []);

  async function onLogin(e: FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      const body = await login(username, password);
      setMe(body.admin);
      setMessage("Signed in.");
    } catch (err) {
      setMe(null);
      setError(err instanceof Error ? err.message : "login failed");
    }
  }

  async function onLogout() {
    await logout();
    setMe(null);
    setUser(null);
    setMessage("Signed out.");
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
        Browser panel. Staff table <code>admins</code> (not Telegram <code>users</code>). API via{" "}
        {apiURL() || "same origin"} · <a href={`${apiURL()}/v1/admin/docs`}>docs</a>
      </p>

      {!me ? (
        <form onSubmit={onLogin} className="card">
          <label>
            Username
            <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" />
          </label>
          <label>
            Password
            <input
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              type="password"
              autoComplete="current-password"
            />
          </label>
          <button type="submit">Sign in</button>
        </form>
      ) : (
        <>
          <p className="ok">
            {me.display_name || me.username} · {String(me.attrs.department ?? "")} · clearance{" "}
            {String(me.attrs.clearance ?? "")} · max {String(me.attrs.max_amount ?? "")}
          </p>
          <button type="button" className="secondary" onClick={onLogout}>
            Sign out
          </button>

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
        </>
      )}

      {message && <p className="ok">{message}</p>}
      {error && <p className="err">{error}</p>}
    </main>
  );
}
