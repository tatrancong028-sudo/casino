import { useEffect, useState } from "react";
import { AuthError, Principal, RoomLive, WalletStats, adminJSON } from "../api";
import { Action, can } from "../can";
import { formatDong, formatWhen } from "../format";

type Props = {
  me: Principal;
  onAuthLost: () => void;
  onOpenRoom: (roomId: string) => void;
};

export function HomePage({ me, onAuthLost, onOpenRoom }: Props) {
  const [rooms, setRooms] = useState<RoomLive[]>([]);
  const [stats, setStats] = useState<WalletStats | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const canRooms = can(me, Action.RoomRead);
  const canStats = can(me, Action.StatsRead);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      setBusy(true);
      setError(null);
      try {
        if (canRooms) {
          const body = await adminJSON<{ rooms: RoomLive[] }>("/v1/admin/rooms");
          if (!cancelled) {
            setRooms((body.rooms ?? []).filter((r) => r.game !== "slot"));
          }
        }
        if (canStats) {
          const body = await adminJSON<WalletStats>("/v1/admin/stats/wallets");
          if (!cancelled) {
            setStats(body);
          }
        }
      } catch (err) {
        if (err instanceof AuthError) {
          onAuthLost();
          return;
        }
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "không tải được Giám sát");
        }
      } finally {
        if (!cancelled) {
          setBusy(false);
        }
      }
    }
    void load();
    const t = window.setInterval(() => void load(), 5000);
    return () => {
      cancelled = true;
      window.clearInterval(t);
    };
  }, [canRooms, canStats, me, onAuthLost]);

  if (!canRooms && !canStats) {
    return (
      <section className="card">
        <h2>Giám sát</h2>
        <p className="err">ABAC: không có quyền room.read hoặc stats.read</p>
      </section>
    );
  }

  return (
    <section>
      <h2>Giám sát</h2>
      <p className="muted">Phòng đang chạy{busy ? " · đang làm mới…" : ""}</p>

      {canStats && (
        <div className="card">
          <h3>Float chip</h3>
          {stats ? (
            <dl className="facts">
              <dt>Tổng ví</dt>
              <dd className="balance">{formatDong(stats.balance_sum)}</dd>
              <dt>admin_credit</dt>
              <dd className="pos">{formatDong(stats.admin_credit_sum)}</dd>
              <dt>admin_debit</dt>
              <dd className="neg">{formatDong(stats.admin_debit_sum)}</dd>
              <dt>Cược đang giữ</dt>
              <dd>{formatDong(stats.held_stake_sum)}</dd>
            </dl>
          ) : (
            <p className="muted">Đang tải thống kê…</p>
          )}
        </div>
      )}

      {canRooms && (
        <div className="card">
          <h3>Sảnh</h3>
          {rooms.length === 0 ? (
            <p className="muted">Không có phòng.</p>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Phòng</th>
                    <th>Game</th>
                    <th>Trạng thái</th>
                    <th>Phase</th>
                    <th>Seq</th>
                    <th>Đóng cược</th>
                    <th>Pot</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {rooms.map((r) => (
                    <tr key={r.id}>
                      <td>
                        <code>{r.id}</code>
                      </td>
                      <td>{r.game}</td>
                      <td>
                        <span className={`badge ${r.status}`}>{r.status}</span>
                      </td>
                      <td>
                        <span className="badge">{r.phase || "—"}</span>
                      </td>
                      <td>{r.seq ?? "—"}</td>
                      <td>{formatWhen(r.betting_closes_at ?? undefined)}</td>
                      <td>
                        {r.pots && Object.keys(r.pots).length > 0
                          ? Object.entries(r.pots)
                              .map(([m, v]) => `${m}:${formatDong(v)}`)
                              .join(" · ")
                          : "—"}
                      </td>
                      <td>
                        <button type="button" className="secondary" onClick={() => onOpenRoom(r.id)}>
                          Ván
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}

      {error && <p className="err">{error}</p>}
    </section>
  );
}
