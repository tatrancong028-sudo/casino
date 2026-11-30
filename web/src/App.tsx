import { FormEvent, useState } from "react";
import { apiURL, getToken, publicFetch, setToken } from "./api";

type Room = {
  id: string;
  game: string;
  status: string;
  phase?: string;
};

export function App() {
  const [token, setTok] = useState(getToken);
  const [rooms, setRooms] = useState<Room[] | null>(null);
  const [health, setHealth] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  function save(e: FormEvent) {
    e.preventDefault();
    setToken(token);
    setError(null);
  }

  async function ping() {
    const res = await fetch(`${apiURL()}/healthz`);
    setHealth(res.ok ? "ok" : `HTTP ${res.status}`);
  }

  async function loadRooms() {
    setError(null);
    const res = await publicFetch("/v1/rooms");
    const body = await res.json();
    if (!res.ok) {
      setRooms(null);
      setError(body.error?.message ?? "Need a player JWT (Mini App login).");
      return;
    }
    setRooms(body.rooms ?? []);
  }

  return (
    <main>
      <h1>Web client</h1>
      <p className="muted">
        Browser lobby. Player auth is Telegram Mini App JWT — paste a token from{" "}
        <code>POST /v1/auth/telegram</code> for local testing. Games in Telegram live in{" "}
        <code>miniapp/</code>.
      </p>
      <p className="muted">
        API {apiURL()} · <a href={`${apiURL()}/v1/docs`}>public docs</a>
      </p>

      <form onSubmit={save} className="card">
        <label>
          JWT
          <input value={token} onChange={(e) => setTok(e.target.value)} />
        </label>
        <button type="submit">Save token</button>
      </form>

      <div className="row">
        <button type="button" onClick={ping}>
          Health
        </button>
        <button type="button" className="secondary" onClick={loadRooms}>
          List rooms
        </button>
      </div>
      {health && <p className="ok">healthz: {health}</p>}
      {error && <p className="err">{error}</p>}
      {rooms && (
        <ul>
          {rooms.map((r) => (
            <li key={r.id}>
              {r.id} · {r.game} · {r.status}
              {r.phase ? ` · ${r.phase}` : ""}
            </li>
          ))}
        </ul>
      )}
    </main>
  );
}
