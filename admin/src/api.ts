const TOKEN = "casino.adminToken";

export function apiURL(): string {
  return import.meta.env.VITE_API_URL || "";
}

export function getToken(): string {
  return sessionStorage.getItem(TOKEN) ?? "";
}

export function setToken(token: string): void {
  if (token) {
    sessionStorage.setItem(TOKEN, token);
  } else {
    sessionStorage.removeItem(TOKEN);
  }
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export class AuthError extends ApiError {
  constructor() {
    super(401, "unauthorized", "phiên hết hạn");
  }
}

export async function adminFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  const token = getToken();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (init.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  return fetch(`${apiURL()}${path}`, { ...init, headers, credentials: "include" });
}

export async function adminJSON<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await adminFetch(path, init);
  const body = await res.json().catch(() => ({}));
  if (res.status === 401) {
    setToken("");
    throw new AuthError();
  }
  if (!res.ok) {
    throw new ApiError(res.status, body.error?.code ?? "error", body.error?.message ?? res.statusText);
  }
  return body as T;
}

export async function login(username: string, password: string): Promise<{ token: string; admin: Principal }> {
  const res = await fetch(`${apiURL()}/v1/admin/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ username, password }),
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(res.status, body.error?.code ?? "error", body.error?.message ?? "đăng nhập thất bại");
  }
  setToken(body.token);
  return body;
}

export async function logout(): Promise<void> {
  await fetch(`${apiURL()}/v1/admin/auth/logout`, { method: "POST", credentials: "include" });
  setToken("");
}

export type Principal = {
  id: string;
  username: string;
  display_name: string;
  status: string;
  attrs: Record<string, unknown>;
};

export type Player = {
  id: string;
  telegram_user_id: number;
  display_name: string;
  status: string;
  balance: number;
  created_at?: string;
};

export type LedgerEntry = {
  id: string;
  user_id: string;
  delta: number;
  balance_after: number;
  type: string;
  ref_type: string;
  ref_id: string;
  request_id: string;
  note: string;
  created_at: string;
  round_id?: string | null;
};

export type Round = {
  id: string;
  room_id: string;
  game: string;
  seq: number;
  phase: string;
  result?: unknown;
  betting_closes_at: string;
  created_at: string;
  settled_at?: string | null;
};

export type Bet = {
  id: string;
  round_id: string;
  user_id: string;
  client_bet_id: string;
  market: string;
  stake: number;
  status: string;
  payout: number;
  created_at: string;
};

export type Policy = {
  id: string;
  name: string;
  action: string;
  effect: string;
  when?: unknown;
};

export type RoomLive = {
  id: string;
  game: string;
  status: string;
  phase?: string;
  round_id?: string | null;
  seq?: number;
  betting_closes_at?: string | null;
  pots?: Record<string, number>;
  markets?: string[];
  min_bet?: number;
  max_bet?: number;
};

export type WalletStats = {
  balance_sum: number;
  admin_credit_sum: number;
  admin_debit_sum: number;
  held_stake_sum: number;
};

export type AuditEntry = {
  id: string;
  admin_id: string;
  username: string;
  action: string;
  effect: string;
  policy_name: string;
  resource: Record<string, unknown>;
  reason: string;
  created_at: string;
};
