package game

import "encoding/json"

type Factory func() Module

func HasMarket(m Module, id string) bool {
	for _, mk := range m.Markets() {
		if mk.ID == id {
			return true
		}
	}
	return false
}

func MarketIDs(m Module) []string {
	ms := m.Markets()
	out := make([]string, 0, len(ms))
	for _, mk := range ms {
		out = append(out, mk.ID)
	}
	return out
}

func MustRaw(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
