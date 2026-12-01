import { FormEvent, useEffect, useState } from "react";
import { AuthError, Principal, adminJSON } from "../api";
import { Action, can } from "../can";
import { formatDong } from "../format";

type Props = {
  me: Principal;
  onAuthLost: () => void;
};

const DEPARTMENTS = ["ops", "finance", "support"] as const;
const CLEARANCES = ["standard", "full"] as const;

export function StaffPage({ me, onAuthLost }: Props) {
  const [staff, setStaff] = useState<Principal[]>([]);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [department, setDepartment] = useState<(typeof DEPARTMENTS)[number]>("support");
  const [clearance, setClearance] = useState<(typeof CLEARANCES)[number]>("standard");
  const [maxAmt, setMaxAmt] = useState("0");
  const [editId, setEditId] = useState<string | null>(null);
  const [editDept, setEditDept] = useState<(typeof DEPARTMENTS)[number]>("support");
  const [editClearance, setEditClearance] = useState<(typeof CLEARANCES)[number]>("standard");
  const [editMax, setEditMax] = useState("0");
  const [resetId, setResetId] = useState<string | null>(null);
  const [resetPassword, setResetPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function load() {
    const body = await adminJSON<{ admins: Principal[] }>("/v1/admin/admins");
    setStaff(body.admins ?? []);
  }

  useEffect(() => {
    if (!can(me, Action.AdminManage)) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        await load();
      } catch (err) {
        if (err instanceof AuthError) {
          onAuthLost();
          return;
        }
        if (!cancelled) {
          setError(err instanceof Error ? err.message : "không tải được nhân sự");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [me, onAuthLost]);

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

  async function onCreate(e: FormEvent) {
    e.preventDefault();
    const max_amount = Number(maxAmt);
    if (!Number.isInteger(max_amount) || max_amount < 0) {
      setError("max_amount phải là số nguyên ≥ 0");
      return;
    }
    setBusy(true);
    setError(null);
    setMessage(null);
    try {
      await catchAuth(() =>
        adminJSON<Principal>("/v1/admin/admins", {
          method: "POST",
          body: JSON.stringify({
            username: username.trim(),
            password,
            display_name: displayName.trim() || username.trim(),
            department,
            clearance,
            max_amount,
          }),
        }),
      );
      setUsername("");
      setPassword("");
      setDisplayName("");
      setMessage("Đã tạo nhân sự.");
      await catchAuth(() => load());
    } catch (err) {
      setError(err instanceof Error ? err.message : "tạo thất bại");
    } finally {
      setBusy(false);
    }
  }

  async function onDisable(id: string) {
    if (!window.confirm("Vô hiệu hóa tài khoản nhân sự này? Họ sẽ không đăng nhập được.")) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await catchAuth(() =>
        adminJSON<Principal>(`/v1/admin/admins/${id}/disable`, {
          method: "POST",
          body: "{}",
        }),
      );
      setMessage("Đã vô hiệu hóa nhân sự.");
      await catchAuth(() => load());
    } catch (err) {
      setError(err instanceof Error ? err.message : "vô hiệu hóa thất bại");
    } finally {
      setBusy(false);
    }
  }

  async function onSaveAttrs(e: FormEvent) {
    e.preventDefault();
    if (!editId) {
      return;
    }
    const max_amount = Number(editMax);
    if (!Number.isInteger(max_amount) || max_amount < 0) {
      setError("max_amount phải là số nguyên ≥ 0");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await catchAuth(() =>
        adminJSON<Principal>(`/v1/admin/admins/${editId}/attrs`, {
          method: "POST",
          body: JSON.stringify({
            department: editDept,
            clearance: editClearance,
            max_amount,
          }),
        }),
      );
      setEditId(null);
      setMessage("Đã cập nhật attrs.");
      await catchAuth(() => load());
    } catch (err) {
      setError(err instanceof Error ? err.message : "cập nhật attrs thất bại");
    } finally {
      setBusy(false);
    }
  }

  async function onResetPassword(e: FormEvent) {
    e.preventDefault();
    if (!resetId) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await catchAuth(() =>
        adminJSON<Principal>(`/v1/admin/admins/${resetId}/password`, {
          method: "POST",
          body: JSON.stringify({ password: resetPassword }),
        }),
      );
      setResetId(null);
      setResetPassword("");
      setMessage("Đã đặt lại mật khẩu.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "đặt lại mật khẩu thất bại");
    } finally {
      setBusy(false);
    }
  }

  if (!can(me, Action.AdminManage)) {
    return (
      <section className="card">
        <h2>Nhân sự</h2>
        <p className="err">ABAC: không có quyền admin.manage</p>
      </section>
    );
  }

  return (
    <section>
      <h2>Nhân sự</h2>

      <form onSubmit={onCreate} className="card">
        <h3>Tạo nhân sự</h3>
        <p className="muted">Chỉ enum: department, clearance, max_amount (đồng).</p>
        <label>
          Tên đăng nhập
          <input value={username} onChange={(e) => setUsername(e.target.value)} required autoComplete="off" />
        </label>
        <label>
          Mật khẩu
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
            minLength={8}
            autoComplete="new-password"
          />
        </label>
        <label>
          Tên hiển thị
          <input value={displayName} onChange={(e) => setDisplayName(e.target.value)} />
        </label>
        <label>
          Department
          <select value={department} onChange={(e) => setDepartment(e.target.value as (typeof DEPARTMENTS)[number])}>
            {DEPARTMENTS.map((d) => (
              <option key={d} value={d}>
                {d}
              </option>
            ))}
          </select>
        </label>
        <label>
          Clearance
          <select value={clearance} onChange={(e) => setClearance(e.target.value as (typeof CLEARANCES)[number])}>
            {CLEARANCES.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
        </label>
        <label>
          Max amount (đồng)
          <input value={maxAmt} onChange={(e) => setMaxAmt(e.target.value)} inputMode="numeric" required />
        </label>
        <button type="submit" disabled={busy || !username.trim() || password.length < 8}>
          Tạo
        </button>
      </form>

      <div className="card">
        <h3>Danh bạ</h3>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Tên đăng nhập</th>
                <th>Tên</th>
                <th>Dept</th>
                <th>Clearance</th>
                <th>Max</th>
                <th>Trạng thái</th>
                <th />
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
                  <td>{formatDong(Number(a.attrs.max_amount ?? 0))}</td>
                  <td>
                    <span className={`badge ${a.status}`}>{a.status}</span>
                  </td>
                  <td>
                    <div className="row">
                      <button
                        type="button"
                        className="secondary"
                        disabled={busy || a.status === "disabled" || a.id === me.id}
                        onClick={() => onDisable(a.id)}
                      >
                        Vô hiệu hóa
                      </button>
                      <button
                        type="button"
                        className="secondary"
                        disabled={busy}
                        onClick={() => {
                          setEditId(a.id);
                          setEditDept((String(a.attrs.department ?? "support") as (typeof DEPARTMENTS)[number]) || "support");
                          setEditClearance(
                            (String(a.attrs.clearance ?? "standard") as (typeof CLEARANCES)[number]) || "standard",
                          );
                          setEditMax(String(a.attrs.max_amount ?? 0));
                          setResetId(null);
                        }}
                      >
                        Sửa attrs
                      </button>
                      <button
                        type="button"
                        className="secondary"
                        disabled={busy}
                        onClick={() => {
                          setResetId(a.id);
                          setResetPassword("");
                          setEditId(null);
                        }}
                      >
                        Đặt lại mật khẩu
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {editId && (
        <form onSubmit={onSaveAttrs} className="card">
          <h3>Sửa attrs</h3>
          <p className="muted">
            Id nhân sự <code>{editId}</code>
          </p>
          <label>
            Department
            <select value={editDept} onChange={(e) => setEditDept(e.target.value as (typeof DEPARTMENTS)[number])}>
              {DEPARTMENTS.map((d) => (
                <option key={d} value={d}>
                  {d}
                </option>
              ))}
            </select>
          </label>
          <label>
            Clearance
            <select
              value={editClearance}
              onChange={(e) => setEditClearance(e.target.value as (typeof CLEARANCES)[number])}
            >
              {CLEARANCES.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
          </label>
          <label>
            Max amount
            <input value={editMax} onChange={(e) => setEditMax(e.target.value)} inputMode="numeric" />
          </label>
          <div className="row">
            <button type="submit" disabled={busy}>
              Lưu
            </button>
            <button type="button" className="secondary" onClick={() => setEditId(null)}>
              Hủy
            </button>
          </div>
        </form>
      )}

      {resetId && (
        <form onSubmit={onResetPassword} className="card">
          <h3>Đặt lại mật khẩu</h3>
          <p className="muted">
            Id nhân sự <code>{resetId}</code>
          </p>
          <label>
            Mật khẩu mới
            <input
              type="password"
              value={resetPassword}
              onChange={(e) => setResetPassword(e.target.value)}
              minLength={8}
              required
              autoComplete="new-password"
            />
          </label>
          <div className="row">
            <button type="submit" disabled={busy || resetPassword.length < 8}>
              Đặt lại
            </button>
            <button type="button" className="secondary" onClick={() => setResetId(null)}>
              Hủy
            </button>
          </div>
        </form>
      )}

      {message && <p className="ok">{message}</p>}
      {error && <p className="err">{error}</p>}
    </section>
  );
}
