import { useEffect, useState } from "react";
import { apiURL, getToken, loginWithInitData, publicFetch } from "./api";

type Room = {
  id: string;
  game: string;
  status: string;
  phase?: string;
};

export function App() {
  const [name, setName] = useState<string | null>(null);
  const [rooms, setRooms] = useState<Room[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    const tw = window.Telegram?.WebApp;
    tw?.ready();
    tw?.expand();
    const initData = tw?.initData ?? "";
    async function boot() {
      try {
        if (initData) {
          const { user } = await loginWithInitData(initData);
          setName(user.display_name);
        } else if (!getToken()) {
          setError("Open this app inside Telegram, or mint initData with make -C backend initdata.");
        }
        if (getToken()) {
          const res = await publicFetch("/v1/rooms");
          const body = await res.json();
          if (res.ok) {
            setRooms(body.rooms ?? []);
          }
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : "boot failed");
      } finally {
        setReady(true);
      }
    }
    void boot();
  }, []);

  return (
    <main>
      <h1>Mini App</h1>
      <p className="muted">
        Telegram client. Table games in React, slots in PixiJS (not wired yet). API {apiURL()}.
      </p>
      {!ready && <p className="muted">Connecting…</p>}
      {name && <p className="ok">Signed in as {name}</p>}
      {error && <p className="err">{error}</p>}
      <ul>
        {rooms.map((r) => (
          <li key={r.id}>
            {r.id} · {r.game}
            {r.phase ? ` · ${r.phase}` : ""}
          </li>
        ))}
      </ul>
    </main>
  );
}
