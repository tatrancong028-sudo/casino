package abac

import "github.com/google/uuid"

func mustUUID(s string) uuid.UUID {
	return uuid.MustParse(s)
}

// DefaultPolicies is the seeded rule set. Subject attributes:
//   - department: ops | finance | support
//   - clearance: full | standard
//   - max_amount: int64 ceiling for wallet.credit / wallet.debit (đồng)
func DefaultPolicies() []Policy {
	deptOpsFinance := Condition{Attr: "subject.department", In: []any{"ops", "finance"}}
	deptSupportOps := Condition{Attr: "subject.department", In: []any{"support", "ops"}}
	deptAll := Condition{Attr: "subject.department", In: []any{"ops", "finance", "support"}}
	standardPlus := Condition{Attr: "subject.clearance", In: []any{"standard", "full"}}
	amountOK := Condition{Attr: "resource.amount", LteAttr: "subject.max_amount"}

	return []Policy{
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000001"),
			Name:   "deny-credit-over-max",
			Action: ActionWalletCredit,
			Effect: EffectDeny,
			When:   Condition{Attr: "resource.amount", GtAttr: "subject.max_amount"},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000002"),
			Name:   "deny-debit-over-max",
			Action: ActionWalletDebit,
			Effect: EffectDeny,
			When:   Condition{Attr: "resource.amount", GtAttr: "subject.max_amount"},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000010"),
			Name:   "full-clearance",
			Action: ActionAny,
			Effect: EffectPermit,
			When:   Condition{Attr: "subject.clearance", Eq: "full"},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000020"),
			Name:   "finance-credit",
			Action: ActionWalletCredit,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptOpsFinance, standardPlus, amountOK}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000021"),
			Name:   "finance-debit",
			Action: ActionWalletDebit,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptOpsFinance, standardPlus, amountOK}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000030"),
			Name:   "read-user",
			Action: ActionUserRead,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptAll, standardPlus}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000031"),
			Name:   "lock-user",
			Action: ActionUserLock,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptSupportOps, standardPlus}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000032"),
			Name:   "unlock-user",
			Action: ActionUserUnlock,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptSupportOps, standardPlus}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000033"),
			Name:   "read-ledger",
			Action: ActionLedgerRead,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptAll, standardPlus}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000034"),
			Name:   "read-round",
			Action: ActionRoundRead,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptAll, standardPlus}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000035"),
			Name:   "read-room",
			Action: ActionRoomRead,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptAll, standardPlus}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000036"),
			Name:   "read-audit",
			Action: ActionAuditRead,
			Effect: EffectPermit,
			When:   Condition{All: []Condition{deptAll, standardPlus}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000037"),
			Name:   "read-stats",
			Action: ActionStatsRead,
			Effect: EffectPermit,
			When: Condition{All: []Condition{
				Condition{Attr: "subject.department", In: []any{"ops", "finance"}},
				standardPlus,
			}},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000038"),
			Name:   "void-round",
			Action: ActionRoundVoid,
			Effect: EffectPermit,
			When:   Condition{Attr: "subject.clearance", Eq: "full"},
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000040"),
			Name:   "read-admin",
			Action: ActionAdminRead,
			Effect: EffectPermit,
			When:   standardPlus,
		},
		{
			ID:     mustUUID("11111111-0000-4000-8000-000000000041"),
			Name:   "manage-admin",
			Action: ActionAdminManage,
			Effect: EffectPermit,
			When:   Condition{Attr: "subject.clearance", Eq: "full"},
		},
	}
}

func FullAttrs() map[string]any {
	return map[string]any{
		"department": "ops",
		"clearance":  "full",
		"max_amount": int64(1_000_000_000_000),
	}
}

func FinanceAttrs(max int64) map[string]any {
	return map[string]any{
		"department": "finance",
		"clearance":  "standard",
		"max_amount": max,
	}
}

func SupportAttrs() map[string]any {
	return map[string]any{
		"department": "support",
		"clearance":  "standard",
		"max_amount": int64(0),
	}
}
