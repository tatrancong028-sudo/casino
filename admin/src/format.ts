const dong = new Intl.NumberFormat("vi-VN");

export function formatDong(n: number | string | null | undefined): string {
  const v = typeof n === "number" ? n : Number(n);
  if (!Number.isFinite(v)) {
    return "—";
  }
  return `${dong.format(v)} đ`;
}

export function formatWhen(iso: string | null | undefined): string {
  if (!iso) {
    return "—";
  }
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return iso;
  }
  return d.toLocaleString("vi-VN");
}

export function prettyJSON(v: unknown): string {
  if (v == null) {
    return "—";
  }
  if (typeof v === "string") {
    try {
      return JSON.stringify(JSON.parse(v), null, 2);
    } catch {
      return v;
    }
  }
  return JSON.stringify(v, null, 2);
}

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

export function looksLikeUUID(s: string): boolean {
  return UUID_RE.test(s.trim());
}
