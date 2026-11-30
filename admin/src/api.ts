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

export async function login(username: string, password: string): Promise<{ token: string; admin: Principal }> {
  const res = await fetch(`${apiURL()}/v1/admin/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ username, password }),
  });
  const body = await res.json();
  if (!res.ok) {
    throw new Error(body.error?.message ?? "login failed");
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
