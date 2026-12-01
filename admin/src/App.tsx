import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { AuthError, Principal, adminJSON, apiURL, login, logout } from "./api";
import { Action, can } from "./can";
import { AuditPage } from "./pages/AuditPage";
import { HomePage } from "./pages/HomePage";
import { MePage } from "./pages/MePage";
import { RoundsPage } from "./pages/RoundsPage";
import { StaffPage } from "./pages/StaffPage";
import { UsersPage } from "./pages/UsersPage";

type Page = "home" | "users" | "rounds" | "staff" | "audit" | "me";

type RouteState = {
  page: Page;
  userId?: string;
  roundId?: string;
  roomId?: string;
};

function parseHash(): RouteState {
  const raw = (window.location.hash || "").replace(/^#\/?/, "");
  const [path, query = ""] = raw.split("?");
  const params = new URLSearchParams(query);
  const base = (path || "home").split("/")[0] as Page;
  const page: Page =
    base === "users" || base === "rounds" || base === "staff" || base === "audit" || base === "me" || base === "home"
      ? base
      : "home";
  return {
    page,
    userId: params.get("user") || undefined,
    roundId: params.get("round") || undefined,
    roomId: params.get("room") || undefined,
  };
}

function hashFor(state: RouteState): string {
  const qs = new URLSearchParams();
  if (state.userId) {
    qs.set("user", state.userId);
  }
  if (state.roundId) {
    qs.set("round", state.roundId);
  }
  if (state.roomId) {
    qs.set("room", state.roomId);
  }
  const q = qs.toString();
  return q ? `#/${state.page}?${q}` : `#/${state.page}`;
}

export function App() {
  const [username, setUsername] = useState("bootstrap");
  const [password, setPassword] = useState("");
  const [me, setMe] = useState<Principal | null>(null);
  const [route, setRoute] = useState<RouteState>(parseHash);
  const [error, setError] = useState<string | null>(null);
  const [booting, setBooting] = useState(true);

  const onAuthLost = useCallback(() => {
    setMe(null);
    setError("Phiên hết hạn. Đăng nhập lại.");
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
    const onHash = () => setRoute(parseHash());
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  const links = useMemo(() => {
    const items: { id: Page; label: string; show: boolean }[] = [
      { id: "home", label: "Giám sát", show: can(me, Action.RoomRead) || can(me, Action.StatsRead) },
      { id: "users", label: "Người chơi", show: can(me, Action.UserRead) },
      { id: "rounds", label: "Ván", show: can(me, Action.RoundRead) },
      { id: "staff", label: "Nhân sự", show: can(me, Action.AdminManage) },
      { id: "audit", label: "Nhật ký", show: can(me, Action.AuditRead) },
      { id: "me", label: "Tài khoản", show: can(me, Action.AdminRead) },
    ];
    return items.filter((x) => x.show);
  }, [me]);

  function go(next: RouteState) {
    window.location.hash = hashFor(next);
    setRoute(next);
  }

  async function onLogin(e: FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      const body = await login(username, password);
      setMe(body.admin);
      setPassword("");
      const home: Page =
        can(body.admin, Action.RoomRead) || can(body.admin, Action.StatsRead)
          ? "home"
          : can(body.admin, Action.UserRead)
            ? "users"
            : "me";
      go({ page: home });
    } catch (err) {
      setMe(null);
      setError(err instanceof Error ? err.message : "đăng nhập thất bại");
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
        <p className="muted">Đang tải phiên…</p>
      </main>
    );
  }

  return (
    <div className="app">
      <header className="top">
        <div>
          <h1>Quản trị</h1>
          <p className="muted">
            Bảng điều hành · <a href={`${apiURL()}/v1/admin/docs`}>Tài liệu API</a>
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
              Đăng xuất
            </button>
          </div>
        )}
      </header>

      {!me ? (
        <main>
          <form onSubmit={onLogin} className="card">
            <h2>Đăng nhập</h2>
            <p className="muted">
              Bảng nhân sự <code>admins</code>, không phải người chơi Telegram.
            </p>
            <label>
              Tên đăng nhập
              <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" />
            </label>
            <label>
              Mật khẩu
              <input
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                type="password"
                autoComplete="current-password"
              />
            </label>
            <button type="submit">Đăng nhập</button>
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
                className={route.page === l.id ? "active" : ""}
                onClick={(e) => {
                  e.preventDefault();
                  go({ page: l.id });
                }}
              >
                {l.label}
              </a>
            ))}
          </nav>
          <main>
            {route.page === "home" && (
              <HomePage
                me={me}
                onAuthLost={onAuthLost}
                onOpenRoom={(roomId) => go({ page: "rounds", roomId })}
              />
            )}
            {route.page === "users" && (
              <UsersPage
                me={me}
                onAuthLost={onAuthLost}
                initialUserId={route.userId}
                onOpenRound={(roundId) => go({ page: "rounds", roundId })}
              />
            )}
            {route.page === "rounds" && (
              <RoundsPage
                me={me}
                onAuthLost={onAuthLost}
                initialRoundId={route.roundId}
                initialRoomId={route.roomId}
                onOpenUser={(userId) => go({ page: "users", userId })}
              />
            )}
            {route.page === "staff" && <StaffPage me={me} onAuthLost={onAuthLost} />}
            {route.page === "audit" && <AuditPage me={me} onAuthLost={onAuthLost} />}
            {route.page === "me" && <MePage me={me} onAuthLost={onAuthLost} />}
            {error && <p className="err">{error}</p>}
          </main>
        </>
      )}
    </div>
  );
}
