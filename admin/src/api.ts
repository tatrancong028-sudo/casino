const KEY = "casino.adminKey";

export function apiURL(): string {
  return import.meta.env.VITE_API_URL || "http://localhost:8080";
}

export function getAdminKey(): string {
  return localStorage.getItem(KEY) ?? "";
}

export function setAdminKey(key: string): void {
  localStorage.setItem(KEY, key);
}

export async function adminFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  headers.set("X-Admin-Key", getAdminKey());
  if (init.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  return fetch(`${apiURL()}${path}`, { ...init, headers });
}
