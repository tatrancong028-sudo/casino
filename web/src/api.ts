const TOKEN = "casino.webToken";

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
  return fetch(`${apiURL()}${path}`, { ...init, headers });
}
