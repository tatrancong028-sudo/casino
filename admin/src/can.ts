import type { Principal } from "./api";

export const Action = {
  WalletCredit: "wallet.credit",
  WalletDebit: "wallet.debit",
  UserRead: "user.read",
  UserLock: "user.lock",
  UserUnlock: "user.unlock",
  LedgerRead: "ledger.read",
  RoundRead: "round.read",
  RoundVoid: "round.void",
  RoomRead: "room.read",
  AuditRead: "audit.read",
  StatsRead: "stats.read",
  AdminRead: "admin.read",
  AdminManage: "admin.manage",
} as const;

export type ActionName = (typeof Action)[keyof typeof Action];

function str(v: unknown): string {
  return String(v ?? "").toLowerCase();
}

function num(v: unknown): number {
  const n = typeof v === "number" ? v : Number(v);
  return Number.isFinite(n) ? n : 0;
}

/** Client-side gate matching seeded ABAC (deny-overrides). Server still enforces. */
export function can(me: Principal | null, action: ActionName, resource: { amount?: number } = {}): boolean {
  if (!me || me.status !== "active") {
    return false;
  }
  const department = str(me.attrs.department);
  const clearance = str(me.attrs.clearance);
  const maxAmount = num(me.attrs.max_amount);
  const standardPlus = clearance === "standard" || clearance === "full";
  const amount = resource.amount;

  if (action === Action.WalletCredit || action === Action.WalletDebit) {
    if (amount != null && (!Number.isFinite(amount) || amount <= 0 || amount > maxAmount)) {
      return false;
    }
  }
  if (clearance === "full") {
    return true;
  }
  if (!standardPlus) {
    return false;
  }

  const finance = department === "ops" || department === "finance";
  const support = department === "support" || department === "ops";
  const allDepts = department === "ops" || department === "finance" || department === "support";

  switch (action) {
    case Action.WalletCredit:
    case Action.WalletDebit:
      return finance && (amount == null || amount <= maxAmount);
    case Action.UserRead:
    case Action.LedgerRead:
    case Action.RoundRead:
    case Action.RoomRead:
    case Action.AuditRead:
      return allDepts;
    case Action.StatsRead:
      return finance;
    case Action.UserLock:
    case Action.UserUnlock:
      return support;
    case Action.RoundVoid:
      return false;
    case Action.AdminRead:
      return true;
    case Action.AdminManage:
      return false;
    default:
      return false;
  }
}

export function maxAmount(me: Principal | null): number {
  return num(me?.attrs.max_amount);
}

export function denyReason(me: Principal | null, action: ActionName, resource: { amount?: number } = {}): string {
  if (can(me, action, resource)) {
    return "";
  }
  if (action === Action.WalletCredit || action === Action.WalletDebit) {
    const amount = resource.amount;
    if (amount != null && (!Number.isFinite(amount) || amount <= 0)) {
      return "số tiền phải là số nguyên dương";
    }
    if (amount != null && amount > maxAmount(me)) {
      return `ABAC: số tiền vượt max_amount (${maxAmount(me)})`;
    }
  }
  return "ABAC: không có quyền cho thao tác này";
}
