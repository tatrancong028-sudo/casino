package abac

import "testing"

func sub(department, clearance string, max int64) Subject {
	return Subject{
		Name:   department,
		Status: "active",
		Attrs: map[string]any{
			"department": department,
			"clearance":  clearance,
			"max_amount": max,
		},
	}
}

func TestFullClearancePermitsAll(t *testing.T) {
	d := Evaluate(DefaultPolicies(), Request{
		Subject:  sub("ops", "full", 1_000_000_000_000),
		Action:   ActionWalletCredit,
		Resource: Resource{"amount": int64(9_000_000_000)},
	})
	if !d.Allowed() {
		t.Fatalf("full clearance should permit, got %+v", d)
	}
}

func TestDenyOverMaxBeatsFull(t *testing.T) {
	// Deny-overrides: even full clearance cannot exceed max_amount.
	d := Evaluate(DefaultPolicies(), Request{
		Subject:  sub("ops", "full", 1000),
		Action:   ActionWalletCredit,
		Resource: Resource{"amount": int64(1001)},
	})
	if d.Allowed() {
		t.Fatalf("expected deny over max, got %+v", d)
	}
}

func TestFinanceCanCreditWithinMax(t *testing.T) {
	d := Evaluate(DefaultPolicies(), Request{
		Subject:  sub("finance", "standard", 10_000_000),
		Action:   ActionWalletCredit,
		Resource: Resource{"amount": int64(100_000)},
	})
	if !d.Allowed() {
		t.Fatalf("finance credit within max: %+v", d)
	}
}

func TestSupportCannotCredit(t *testing.T) {
	d := Evaluate(DefaultPolicies(), Request{
		Subject:  sub("support", "standard", 0),
		Action:   ActionWalletCredit,
		Resource: Resource{"amount": int64(1)},
	})
	if d.Allowed() {
		t.Fatalf("support must not credit: %+v", d)
	}
}

func TestSupportCanLock(t *testing.T) {
	d := Evaluate(DefaultPolicies(), Request{
		Subject: sub("support", "standard", 0),
		Action:  ActionUserLock,
	})
	if !d.Allowed() {
		t.Fatalf("support lock: %+v", d)
	}
}

func TestFinanceCannotLock(t *testing.T) {
	d := Evaluate(DefaultPolicies(), Request{
		Subject: sub("finance", "standard", 10_000_000),
		Action:  ActionUserLock,
	})
	if d.Allowed() {
		t.Fatalf("finance must not lock: %+v", d)
	}
}

func TestDefaultDenyUnknownAction(t *testing.T) {
	d := Evaluate(DefaultPolicies(), Request{
		Subject: sub("finance", "standard", 1),
		Action:  "wallet.explode",
	})
	if d.Allowed() {
		t.Fatalf("unknown action must deny: %+v", d)
	}
}
