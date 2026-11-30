import { FormEvent, useState } from "react";
import { AuthError, Bet, Principal, Round, adminJSON } from "../api";
import { Action, can } from "../can";
import { formatDong, formatWhen, looksLikeUUID, prettyJSON } from "../format";

type Props = {
  me: Principal;
  onAuthLost: () => void;
};

export function RoundsPage({ me, onAuthLost }: Props) {
  const [roundId, setRoundId] = useState("");
  const [round, setRound] = useState<Round | null>(null);
  const [bets, setBets] = useState<Bet[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function lookup(e: FormEvent) {
    e.preventDefault();
    const id = roundId.trim();
    setError(null);
    if (!looksLikeUUID(id)) {
      setError("round id must be a UUID");
      return;
    }
    setBusy(true);
    try {
      const body = await adminJSON<{ round: Round; bets: Bet[] }>(`/v1/admin/rounds/${id}`);
      setRound(body.round);
      setBets(body.bets ?? []);
    } catch (err) {
      if (err instanceof AuthError) {
        onAuthLost();
        return;
      }
      setRound(null);
      setBets([]);
      setError(err instanceof Error ? err.message : "lookup failed");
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

  return (
    <section>
      <h2>Rounds</h2>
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
          <h3>
            {round.game} · seq {round.seq}
          </h3>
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
                  </tr>
                </thead>
                <tbody>
                  {bets.map((b) => (
                    <tr key={b.id}>
                      <td>{formatWhen(b.created_at)}</td>
                      <td>
                        <code>{b.user_id}</code>
                      </td>
                      <td>{b.market}</td>
                      <td>{formatDong(b.stake)}</td>
                      <td>
                        <span className="badge">{b.status}</span>
                      </td>
                      <td>{formatDong(b.payout)}</td>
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
