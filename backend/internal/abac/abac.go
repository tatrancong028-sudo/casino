// Package abac is a small attribute-based access control engine for the admin API.
//
// A request is a (subject, action, resource) triple. Policies are deny-overrides:
// any matching deny wins; otherwise at least one matching permit is required.
// No match is deny.
package abac

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

const (
	ActionWalletCredit = "wallet.credit"
	ActionWalletDebit  = "wallet.debit"
	ActionUserRead     = "user.read"
	ActionUserLock     = "user.lock"
	ActionUserUnlock   = "user.unlock"
	ActionLedgerRead   = "ledger.read"
	ActionRoundRead    = "round.read"
	ActionRoundVoid    = "round.void"
	ActionRoomRead     = "room.read"
	ActionAuditRead    = "audit.read"
	ActionStatsRead    = "stats.read"
	ActionAdminRead    = "admin.read"
	ActionAdminManage  = "admin.manage"
	ActionAny          = "*"
)

const (
	EffectPermit = "permit"
	EffectDeny   = "deny"
)

// Subject is the admin principal. Business attributes live in Attrs
// (department, clearance, max_amount).
type Subject struct {
	ID     uuid.UUID
	Name   string
	Status string
	Attrs  map[string]any
}

// Resource is the object of the action (amount, user_id, ...).
type Resource map[string]any

// Environment is optional request context (path, method).
type Environment map[string]any

type Request struct {
	Subject  Subject
	Action   string
	Resource Resource
	Env      Environment
}

type Policy struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Action string    `json:"action"`
	Effect string    `json:"effect"`
	When   Condition `json:"when"`
}

// Condition is a JSON-serializable predicate over dotted attributes
// (subject.department, resource.amount, env.path).
type Condition struct {
	All     []Condition `json:"all,omitempty"`
	Any     []Condition `json:"any,omitempty"`
	Attr    string      `json:"attr,omitempty"`
	Eq      any         `json:"eq,omitempty"`
	Neq     any         `json:"neq,omitempty"`
	In      []any       `json:"in,omitempty"`
	Gte     any         `json:"gte,omitempty"`
	Lte     any         `json:"lte,omitempty"`
	Gt      any         `json:"gt,omitempty"`
	Lt      any         `json:"lt,omitempty"`
	EqAttr  string      `json:"eq_attr,omitempty"`
	LteAttr string      `json:"lte_attr,omitempty"`
	GteAttr string      `json:"gte_attr,omitempty"`
	GtAttr  string      `json:"gt_attr,omitempty"`
}

type Decision struct {
	Effect     string   `json:"effect"`
	PolicyIDs  []string `json:"policy_ids,omitempty"`
	PolicyName string   `json:"policy,omitempty"`
	Reason     string   `json:"reason"`
}

func (d Decision) Allowed() bool {
	return d.Effect == EffectPermit
}

func Evaluate(policies []Policy, req Request) Decision {
	attrs := flatten(req)
	var denies, permits []Policy
	for _, p := range policies {
		if p.Action != ActionAny && p.Action != req.Action {
			continue
		}
		ok, err := match(p.When, attrs)
		if err != nil || !ok {
			continue
		}
		if p.Effect == EffectDeny {
			denies = append(denies, p)
		} else if p.Effect == EffectPermit {
			permits = append(permits, p)
		}
	}
	if len(denies) > 0 {
		return Decision{
			Effect:     EffectDeny,
			PolicyIDs:  ids(denies),
			PolicyName: denies[0].Name,
			Reason:     fmt.Sprintf("denied by %s", denies[0].Name),
		}
	}
	if len(permits) > 0 {
		return Decision{
			Effect:     EffectPermit,
			PolicyIDs:  ids(permits),
			PolicyName: permits[0].Name,
			Reason:     fmt.Sprintf("permitted by %s", permits[0].Name),
		}
	}
	return Decision{
		Effect: EffectDeny,
		Reason: fmt.Sprintf("no permit for action %s", req.Action),
	}
}

func ids(ps []Policy) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.ID.String())
	}
	return out
}

func flatten(req Request) map[string]any {
	out := map[string]any{
		"subject.id":     req.Subject.ID.String(),
		"subject.name":   req.Subject.Name,
		"subject.status": req.Subject.Status,
		"action":         req.Action,
	}
	for k, v := range req.Subject.Attrs {
		out["subject."+k] = v
	}
	for k, v := range req.Resource {
		out["resource."+k] = v
	}
	for k, v := range req.Env {
		out["env."+k] = v
	}
	return out
}

func match(c Condition, attrs map[string]any) (bool, error) {
	if len(c.All) > 0 {
		for _, child := range c.All {
			ok, err := match(child, attrs)
			if err != nil || !ok {
				return ok, err
			}
		}
		return true, nil
	}
	if len(c.Any) > 0 {
		for _, child := range c.Any {
			ok, err := match(child, attrs)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	}
	if c.Attr == "" {
		// Empty condition matches (used only as a no-op leaf).
		return true, nil
	}
	got, ok := attrs[c.Attr]
	if !ok {
		return false, nil
	}
	if c.Eq != nil && !equal(got, c.Eq) {
		return false, nil
	}
	if c.Neq != nil && equal(got, c.Neq) {
		return false, nil
	}
	if c.In != nil {
		found := false
		for _, v := range c.In {
			if equal(got, v) {
				found = true
				break
			}
		}
		if !found {
			return false, nil
		}
	}
	if c.Gte != nil {
		cmp, err := compare(got, c.Gte)
		if err != nil || cmp < 0 {
			return false, err
		}
	}
	if c.Lte != nil {
		cmp, err := compare(got, c.Lte)
		if err != nil || cmp > 0 {
			return false, err
		}
	}
	if c.Gt != nil {
		cmp, err := compare(got, c.Gt)
		if err != nil || cmp <= 0 {
			return false, err
		}
	}
	if c.Lt != nil {
		cmp, err := compare(got, c.Lt)
		if err != nil || cmp >= 0 {
			return false, err
		}
	}
	if c.EqAttr != "" {
		other, ok := attrs[c.EqAttr]
		if !ok || !equal(got, other) {
			return false, nil
		}
	}
	if c.LteAttr != "" {
		other, ok := attrs[c.LteAttr]
		if !ok {
			return false, nil
		}
		cmp, err := compare(got, other)
		if err != nil || cmp > 0 {
			return false, err
		}
	}
	if c.GteAttr != "" {
		other, ok := attrs[c.GteAttr]
		if !ok {
			return false, nil
		}
		cmp, err := compare(got, other)
		if err != nil || cmp < 0 {
			return false, err
		}
	}
	if c.GtAttr != "" {
		other, ok := attrs[c.GtAttr]
		if !ok {
			return false, nil
		}
		cmp, err := compare(got, other)
		if err != nil || cmp <= 0 {
			return false, err
		}
	}
	return true, nil
}

func equal(a, b any) bool {
	if ia, ok := asInt(a); ok {
		if ib, ok := asInt(b); ok {
			return ia == ib
		}
	}
	return strings.EqualFold(fmt.Sprint(a), fmt.Sprint(b))
}

func compare(a, b any) (int, error) {
	ia, oka := asInt(a)
	ib, okb := asInt(b)
	if !oka || !okb {
		return 0, fmt.Errorf("not comparable")
	}
	switch {
	case ia < ib:
		return -1, nil
	case ia > ib:
		return 1, nil
	default:
		return 0, nil
	}
}

func asInt(v any) (int64, bool) {
	switch t := v.(type) {
	case int:
		return int64(t), true
	case int64:
		return t, true
	case float64:
		return int64(t), true
	case json.Number:
		n, err := t.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(t, 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}
