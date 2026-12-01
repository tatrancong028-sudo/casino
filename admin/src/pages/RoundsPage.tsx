import { FormEvent, useEffect, useState } from "react";
import { AuthError, Bet, Principal, Round, adminJSON } from "../api";
import { Action, can, denyReason } from "../can";
import { formatDong, formatWhen, looksLikeUUID, prettyJSON } from "../format";

type Props = {
  me: Principal;
  onAuthLost: () => void;
  initialRoundId?: string;
  initialRoomId?: string;
  onOpenUser: (userId: string) => void;
};

const LOBBIES = ["taixiu:lobby", "baccarat:lobby", "xocdia:lobby"];

function payoutNote(game: string, bet: Bet): string {
  if (bet.status === "void" || bet.status === "refunded") {
    return "stake returned (void/push)";
  }
  if (bet.status === "lost" || bet.payout === 0) {
    return "loss — payout 0";
  }
  if (bet.status !== "won") {
    return "—";
  }
  const g = game.toLowerCase();
  if (g === "taixiu" || g === "xocdia") {
    return "win includes stake; house rake 2% on winnings (rake_bps=200)";
  }
  if (g === "baccarat") {
    if (bet.market === "banker") {
      return "banker win 1:1 minus 5% commission (floor); rake_bps=0";
    }
    if (bet.market === "tie") {
      return "tie market 8:1; player/banker push on tie";
    }
    return "player win 1:1; rake_bps=0";
  }
  if (g === "slot") {
    return "slot RTP 94%; rake 0";
  }
  return "payout includes stake when won";
}

export function RoundsPage({ me, onAuthLost, initialRoundId, initialRoomId, onOpenUser }: Props) {
  const [roundId, setRoundId] = useState(initialRoundId || "");
  const [roomId, setRoomId] = useState(initialRoomId || LOBBIES[0]);
  const [rounds, setRounds] = useState<Round[]>([]);
  const [round, setRound] = useState<Round | null>(null);
  const [bets, setBets] = useState<Bet[]>([]);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const canVoid = can(me, Action.RoundVoid);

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

  async function loadRoomRounds(id: string) {
    if (!can(me, Action.RoomRead)) {
      setRounds([]);
      return;
    }
    const body = await adminJSON<{ rounds: Round[] }>(
      `/v1/admin/rooms/${encodeURIComponent(id)}/rounds?limit=40`,
    );
    setRounds(body.rounds ?? []);
  }

  async function openRound(id: string) {
    const body = await adminJSON<{ round: Round; bets: Bet[] }>(`/v1/admin/rounds/${id}`);
    setRound(body.round);
    setBets(body.bets ?? []);
    setRoundId(id);
    if (body.round?.room_id) {
      setRoomId(body.round.room_id);
    }
  }

  async function lookup(e: FormEvent) {
    e.preventDefault();
    const id = roundId.trim();
    setError(null);
    setMessage(null);
    if (!looksLikeUUID(id)) {
      setError("round id must be a UUID");
      return;
    }
    setBusy(true);
    try {
      await catchAuth(() => openRound(id));
    } catch (err) {
      setRound(null);
      setBets([]);
      setError(err instanceof Error ? err.message : "lookup failed");
    } finally {
      setBusy(false);
    }
  }

  async function loadList() {
    setError(null);
    setBusy(true);
    try {
      await catchAuth(() => loadRoomRounds(roomId));
    } catch (err) {
      setRounds([]);
      setError(err instanceof Error ? err.message : "list failed");
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    void loadList();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [roomId, me]);

  useEffect(() => {
    if (!initialRoundId) {
      return;
    }
    let cancelled = false;
    void (async () => {
      setBusy(true);
      try {
        await catchAuth(() => openRound(initialRoundId));
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "lookup failed");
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
  }, [initialRoundId]);

  useEffect(() => {
    if (initialRoomId) {
      setRoomId(initialRoomId);
    }
  }, [initialRoomId]);

  async function voidRound() {
    if (!round) {
      return;
    }
    if (!canVoid) {
      setError(denyReason(me, Action.RoundVoid));
      return;
    }
    if (!window.confirm(`Void round ${round.id} (seq ${round.seq})? Held bets will be refunded.`)) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const body = await catchAuth(() =>
        adminJSON<{ round: Round; bets: Bet[] }>(`/v1/admin/rounds/${round.id}/void`, {
          method: "POST",
          body: "{}",
        }),
      );
      if (!body) {
        return;
      }
      setRound(body.round);
      setBets(body.bets ?? []);
      setMessage("Round voided; held stakes refunded.");
      await catchAuth(() => loadRoomRounds(roomId));
    } catch (err) {
      setError(err instanceof Error ? err.message : "void failed");
    } finally {
      setBusy(false);
    }
  }

  if (!can(me, Action.RoundRead)) {
    return (
      <section className="card">
        <h2>Rounds</h2>
        <p className="err">ABAC: no permit for round.read</p>
      </section>
    );
  }

  const voidable = round && (round.phase === "betting" || round.phase === "locked");

  return (
    <section>
      <h2>Rounds</h2>

      {can(me, Action.RoomRead) && (
        <div className="card">
          <h3>By room</h3>
          <label>
            Room
            <select value={roomId} onChange={(e) => setRoomId(e.target.value)}>
              {LOBBIES.map((id) => (
                <option key={id} value={id}>
                  {id}
                </option>
              ))}
              {!LOBBIES.includes(roomId) && roomId && (
                <option value={roomId}>{roomId}</option>
              )}
            </select>
          </label>
          <button type="button" className="secondary" disabled={busy} onClick={() => void loadList()}>
            Refresh list
          </button>
          {rounds.length === 0 ? (
            <p className="muted">No rounds yet.</p>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Seq</th>
                    <th>Phase</th>
                    <th>Created</th>
                    <th>Closes</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {rounds.map((r) => (
                    <tr key={r.id}>
                      <td>{r.seq}</td>
                      <td>
                        <span className="badge">{r.phase}</span>
                      </td>
                      <td>{formatWhen(r.created_at)}</td>
                      <td>{formatWhen(r.betting_closes_at)}</td>
                      <td>
                        <button
                          type="button"
                          className="secondary"
                          disabled={busy}
                          onClick={() => {
                            void (async () => {
                              setBusy(true);
                              setError(null);
                              try {
                                await catchAuth(() => openRound(r.id));
                              } catch (err) {
                                setError(err instanceof Error ? err.message : "lookup failed");
                              } finally {
                                setBusy(false);
                              }
                            })();
                          }}
                        >
                          Open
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

      <form onSubmit={lookup} className="card">
        <label>
          Round UUID
          <input value={roundId} onChange={(e) => setRoundId(e.target.value)} placeholder="uuid" autoComplete="off" />
        </label>
        <button type="submit" disabled={busy || !roundId.trim()}>
          Lookup
        </button>
      </form>

      {round && (
        <div className="card">
          <div className="split">
            <h3>
              {round.game} · seq {round.seq}
            </h3>
            {voidable && (
              <button
                type="button"
                className="secondary"
                disabled={busy || !canVoid}
                title={!canVoid ? denyReason(me, Action.RoundVoid) : ""}
                onClick={() => void voidRound()}
              >
                Void round
              </button>
            )}
          </div>
          <dl className="facts">
            <dt>Round id</dt>
            <dd>
              <code>{round.id}</code>
            </dd>
            <dt>Room</dt>
            <dd>
              <code>{round.room_id}</code>
            </dd>
            <dt>Phase</dt>
            <dd>
              <span className="badge">{round.phase}</span>
            </dd>
            <dt>Betting closes</dt>
            <dd>{formatWhen(round.betting_closes_at)}</dd>
            <dt>Created</dt>
            <dd>{formatWhen(round.created_at)}</dd>
            <dt>Settled</dt>
            <dd>{formatWhen(round.settled_at ?? undefined)}</dd>
          </dl>
          <h4>Result</h4>
          <pre className="json">{prettyJSON(round.result)}</pre>
          <p className="muted">
            Payout notes: TX / xóc đĩa rake 2% on winnings. Baccarat rake 0; banker win takes 5% commission
            (floor); tie pushes player/banker. Slot RTP 94%, rake 0. Payout column includes stake when won.
          </p>
        </div>
      )}

      {round && (
        <div className="card">
          <h3>Bets ({bets.length})</h3>
          {bets.length === 0 ? (
            <p className="muted">No bets on this round.</p>
          ) : (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>When</th>
                    <th>User</th>
                    <th>Market</th>
                    <th>Stake</th>
                    <th>Status</th>
                    <th>Payout</th>
                    <th>Note</th>
                  </tr>
                </thead>
                <tbody>
                  {bets.map((b) => (
                    <tr key={b.id}>
                      <td>{formatWhen(b.created_at)}</td>
                      <td>
                        <button type="button" className="linkish" onClick={() => onOpenUser(b.user_id)}>
                          {b.user_id.slice(0, 8)}…
                        </button>
                      </td>
                      <td>{b.market}</td>
                      <td>{formatDong(b.stake)}</td>
                      <td>
                        <span className="badge">{b.status}</span>
                      </td>
                      <td>{formatDong(b.payout)}</td>
                      <td className="muted">{payoutNote(round.game, b)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}

      {message && <p className="ok">{message}</p>}
      {error && <p className="err">{error}</p>}
    </section>
  );
}
