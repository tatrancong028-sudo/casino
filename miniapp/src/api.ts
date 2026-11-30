const TOKEN = "casino.miniappToken";

export function apiURL(): string {
  return import.meta.env.VITE_API_URL || "http://localhost:8080";
}

export function getToken(): string {
  return localStorage.getItem(TOKEN) ?? "";
}

export function setToken(token: string): void {
  localStorage.setItem(TOKEN, token);
}

export async function publicFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  const token = getToken();
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (init.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  return fetch(`${apiURL()}${path}`, { ...init, headers });
}

export async function loginWithInitData(initData: string): Promise<{ token: string; user: { display_name: string; balance: number } }> {
  const res = await fetch(`${apiURL()}/v1/auth/telegram`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ initData }),
  });
  const body = await res.json();
  if (!res.ok) {
    throw new Error(body.error?.message ?? "auth failed");
  }
  setToken(body.token);
  return body;
}
