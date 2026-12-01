import { useEffect, useState } from "react";
import { AuthError, Policy, Principal, adminJSON } from "../api";
import { Action, can } from "../can";

type Props = {
  me: Principal;
  onAuthLost: () => void;
};

export function MePage({ me, onAuthLost }: Props) {
  const [policies, setPolicies] = useState<Policy[] | null>(null);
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
      } catch (err) {
        if (err instanceof AuthError) {
          onAuthLost();
          return;
        }
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "không tải được tài khoản");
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
      <h2>Tài khoản</h2>
      <div className="card">
        <dl className="facts">
          <dt>Tên đăng nhập</dt>
          <dd>
            <code>{me.username}</code>
          </dd>
          <dt>Tên hiển thị</dt>
          <dd>{me.display_name || "—"}</dd>
          <dt>Trạng thái</dt>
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
        {can(me, Action.AdminManage) && (
          <p className="muted">
            Tạo / vô hiệu hóa / attrs / đặt lại mật khẩu nhân sự nằm ở trang <a href="#/staff">Nhân sự</a>.
          </p>
        )}
      </div>

      {can(me, Action.AdminRead) && (
        <div className="card">
          <h3>Chính sách ABAC</h3>
          <p className="muted">
            Deny-overrides. Server tải lại attrs mỗi request; danh sách này là những gì API đang đánh giá.
          </p>
          {policies && policies.length === 0 && <p className="muted">Không có chính sách.</p>}
          {policies && policies.length > 0 && (
            <div className="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>Tên</th>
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

      {error && <p className="err">{error}</p>}
    </section>
  );
}
