package abac

import (
	"sync"
)

type Engine struct {
	mu       sync.RWMutex
	policies []Policy
}

func NewEngine() *Engine {
	return &Engine{policies: DefaultPolicies()}
}

func (e *Engine) Set(policies []Policy) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.policies = append([]Policy(nil), policies...)
}

func (e *Engine) Policies() []Policy {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Policy, len(e.policies))
	copy(out, e.policies)
	return out
}

func (e *Engine) Decide(req Request) Decision {
	return Evaluate(e.Policies(), req)
}
