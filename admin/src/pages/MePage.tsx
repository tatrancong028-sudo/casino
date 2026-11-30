import { useEffect, useState } from "react";
import { AuthError, Policy, Principal, adminJSON } from "../api";
import { Action, can } from "../can";

type Props = {
  me: Principal;
  onAuthLost: () => void;
};

export function MePage({ me, onAuthLost }: Props) {
  const [policies, setPolicies] = useState<Policy[] | null>(null);
  const [staff, setStaff] = useState<Principal[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      try {
        if (can(me, Action.AdminRead)) {
          const body = await adminJSON<{ policies: Policy[] }>("/v1/admin/policies");
          if (!cancelled) {
            setPolicies(body.policies ?? []);
          }
        }
        if (can(me, Action.AdminManage)) {
          const body = await adminJSON<{ admins: Principal[] }>("/v1/admin/admins");
          if (!cancelled) {
            setStaff(body.admins ?? []);
          }
        }
      } catch (err) {
        if (err instanceof AuthError) {
          onAuthLost();
          return;
        }
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "failed to load account");
        }
      }
    }
    void load();
    return () => {
      cancelled = true;
    };
  }, [me, onAuthLost]);

  return (
    <section>
      <h2>Account</h2>
      <div className="card">
        <dl className="facts">
          <dt>Username</dt>
          <dd>
            <code>{me.username}</code>
          </dd>
          <dt>Display name</dt>
          <dd>{me.display_name || "—"}</dd>
          <dt>Status</dt>
          <dd>
            <span className={`badge ${me.status}`}>{me.status}</span>
          </dd>
          <dt>Department</dt>
          <dd>{String(me.attrs.department ?? "—")}</dd>
          <dt>Clearance</dt>
          <dd>{String(me.attrs.clearance ?? "—")}</dd>
          <dt>Max amount</dt>
          <dd>{String(me.attrs.max_amount ?? "—")}</dd>
          <dt>Admin id</dt>
          <dd>
            <code>{me.id}</code>
          </dd>
        </dl>
      </div>

      {can(me, Action.AdminRead) && (
        <div className="card">
          <h3>ABAC policies</h3>
          <p className="muted">Deny-overrides. Server reloads attrs on every request; this list is what the API currently evaluates.</p>
          {policies && policies.length === 0 && <p className="muted">No policies.</p>}
          {policies && policies.length > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Action</th>
                    <th>Effect</th>
                  </tr>
                </thead>
                <tbody>
                  {policies.map((p) => (
                    <tr key={p.id}>
                      <td>{p.name}</td>
                      <td>
                        <code>{p.action}</code>
                      </td>
                      <td>
                        <span className={`badge ${p.effect === "permit" ? "active" : "locked"}`}>{p.effect}</span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}

      {can(me, Action.AdminManage) && staff && (
        <div className="card">
          <h3>Staff</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr>
                  <th>Username</th>
                  <th>Name</th>
                  <th>Dept</th>
                  <th>Clearance</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {staff.map((a) => (
                  <tr key={a.id}>
                    <td>
                      <code>{a.username}</code>
                    </td>
                    <td>{a.display_name}</td>
                    <td>{String(a.attrs.department ?? "")}</td>
                    <td>{String(a.attrs.clearance ?? "")}</td>
                    <td>
                      <span className={`badge ${a.status}`}>{a.status}</span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {error && <p className="err">{error}</p>}
    </section>
  );
}
