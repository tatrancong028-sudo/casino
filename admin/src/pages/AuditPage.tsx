import { FormEvent, useEffect, useState } from "react";
import { AuditEntry, AuthError, Principal, adminJSON } from "../api";
import { Action, can } from "../can";
import { formatWhen, prettyJSON } from "../format";

type Props = {
  me: Principal;
  onAuthLost: () => void;
};

export function AuditPage({ me, onAuthLost }: Props) {
  const [items, setItems] = useState<AuditEntry[]>([]);
  const [action, setAction] = useState("");
  const [nextCursor, setNextCursor] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function load(cursor?: string) {
    setBusy(true);
    setError(null);
    try {
      const qs = new URLSearchParams({ limit: "50" });
      if (action.trim()) {
        qs.set("action", action.trim());
      }
      if (cursor) {
        qs.set("cursor", cursor);
      }
      const body = await adminJSON<{ items: AuditEntry[]; next_cursor: string }>(
        `/v1/admin/audit?${qs.toString()}`,
      );
      const rows = body.items ?? [];
      setItems((prev) => (cursor ? [...prev, ...rows] : rows));
      setNextCursor(body.next_cursor ?? "");
    } catch (err) {
      if (err instanceof AuthError) {
        onAuthLost();
        return;
      }
      setError(err instanceof Error ? err.message : "tải nhật ký thất bại");
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (can(me, Action.AuditRead)) {
      void load();
    }
    // initial load only
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [me]);

  function onFilter(e: FormEvent) {
    e.preventDefault();
    void load();
  }

  if (!can(me, Action.AuditRead)) {
    return (
      <section className="card">
        <h2>Nhật ký</h2>
        <p className="err">ABAC: không có quyền audit.read</p>
      </section>
    );
  }

  return (
    <section>
      <h2>Nhật ký</h2>
      <form onSubmit={onFilter} className="card">
        <label>
          Lọc action
          <input
            value={action}
            onChange={(e) => setAction(e.target.value)}
            placeholder="vd. wallet.credit"
            autoComplete="off"
          />
        </label>
        <button type="submit" disabled={busy}>
          Làm mới
        </button>
      </form>

      <div className="card">
        {items.length === 0 ? (
          <p className="muted">Không có dòng nhật ký.</p>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Thời điểm</th>
                  <th>Admin</th>
                  <th>Action</th>
                  <th>Effect</th>
                  <th>Policy</th>
                  <th>Resource</th>
                  <th>Lý do</th>
                </tr>
              </thead>
              <tbody>
                {items.map((row) => (
                  <tr key={row.id}>
                    <td>{formatWhen(row.created_at)}</td>
                    <td>
                      <code>{row.username || row.admin_id}</code>
                    </td>
                    <td>
                      <code>{row.action}</code>
                    </td>
                    <td>
                      <span className={`badge ${row.effect === "permit" ? "permit" : "deny"}`}>{row.effect}</span>
                    </td>
                    <td>{row.policy_name || "—"}</td>
                    <td>
                      <pre className="json tight">{prettyJSON(row.resource)}</pre>
                    </td>
                    <td>{row.reason || "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {nextCursor && (
          <button type="button" className="secondary" disabled={busy} onClick={() => void load(nextCursor)}>
            Tải thêm
          </button>
        )}
      </div>

      {error && <p className="err">{error}</p>}
    </section>
  );
}
