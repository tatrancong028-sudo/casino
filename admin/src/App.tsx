import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { AuthError, Principal, adminJSON, apiURL, login, logout } from "./api";
import { Action, can } from "./can";
import { MePage } from "./pages/MePage";
import { RoundsPage } from "./pages/RoundsPage";
import { UsersPage } from "./pages/UsersPage";

type Page = "users" | "rounds" | "me";

function pageFromHash(): Page {
  const raw = (window.location.hash || "").replace(/^#\/?/, "");
  if (raw === "rounds" || raw === "me" || raw === "users") {
    return raw;
  }
  return "users";
}

export function App() {
  const [username, setUsername] = useState("bootstrap");
  const [password, setPassword] = useState("");
  const [me, setMe] = useState<Principal | null>(null);
  const [page, setPage] = useState<Page>(pageFromHash);
  const [error, setError] = useState<string | null>(null);
  const [booting, setBooting] = useState(true);

  const onAuthLost = useCallback(() => {
    setMe(null);
    setError("Session expired. Sign in again.");
  }, []);

  async function loadMe() {
    try {
      const body = await adminJSON<Principal>("/v1/admin/me");
      setMe(body);
    } catch (err) {
      setMe(null);
      if (!(err instanceof AuthError)) {
        // Cookie/token missing is expected on first paint.
      }
    } finally {
      setBooting(false);
    }
  }

  useEffect(() => {
    void loadMe();
  }, []);

  useEffect(() => {
    const onHash = () => setPage(pageFromHash());
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  const links = useMemo(() => {
    const items: { id: Page; label: string; show: boolean }[] = [
      { id: "users", label: "Players", show: can(me, Action.UserRead) },
      { id: "rounds", label: "Rounds", show: can(me, Action.RoundRead) },
      { id: "me", label: "Account", show: can(me, Action.AdminRead) },
    ];
    return items.filter((x) => x.show);
  }, [me]);

  function go(id: Page) {
    window.location.hash = `/${id}`;
    setPage(id);
  }

  async function onLogin(e: FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      const body = await login(username, password);
      setMe(body.admin);
      setPassword("");
      const home = can(body.admin, Action.UserRead) ? "users" : "me";
      go(home);
    } catch (err) {
      setMe(null);
      setError(err instanceof Error ? err.message : "login failed");
    }
  }

  async function onLogout() {
    await logout();
    setMe(null);
    setError(null);
  }

  if (booting) {
    return (
      <main>
        <p className="muted">Loading session…</p>
      </main>
    );
  }

  return (
    <div className="app">
      <header className="top">
        <div>
          <h1>Admin</h1>
          <p className="muted">
            Operations panel · <a href={`${apiURL()}/v1/admin/docs`}>API docs</a>
          </p>
        </div>
        {me && (
          <div className="who">
            <div>
              <strong>{me.display_name || me.username}</strong>
              <div className="muted">
                {String(me.attrs.department ?? "—")} · {String(me.attrs.clearance ?? "—")}
              </div>
            </div>
            <button type="button" className="secondary" onClick={onLogout}>
              Sign out
            </button>
          </div>
        )}
      </header>

      {!me ? (
        <main>
          <form onSubmit={onLogin} className="card">
            <h2>Sign in</h2>
            <p className="muted">Staff table <code>admins</code>, not Telegram players.</p>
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
          {error && <p className="err">{error}</p>}
        </main>
      ) : (
        <>
          <nav className="nav">
            {links.map((l) => (
              <a
                key={l.id}
                href={`#/${l.id}`}
                className={page === l.id ? "active" : ""}
                onClick={(e) => {
                  e.preventDefault();
                  go(l.id);
                }}
              >
                {l.label}
              </a>
            ))}
          </nav>
          <main>
            {page === "users" && <UsersPage me={me} onAuthLost={onAuthLost} />}
            {page === "rounds" && <RoundsPage me={me} onAuthLost={onAuthLost} />}
            {page === "me" && <MePage me={me} onAuthLost={onAuthLost} />}
            {error && <p className="err">{error}</p>}
          </main>
        </>
      )}
    </div>
  );
}
