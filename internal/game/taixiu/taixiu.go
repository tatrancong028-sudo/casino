package taixiu

import (
	"encoding/json"
	"math/rand"

	"github.com/tatrancong028-sudo/casino/internal/game"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Markets() []game.Market {
	return []game.Market{{ID: "tai", Odds: 1}, {ID: "xiu", Odds: 1}}
}

type Outcome struct {
	Dice    [3]int `json:"dice"`
	Sum     int    `json:"sum"`
	Outcome string `json:"outcome"`
}

func (Module) Play(rng *rand.Rand, _ json.RawMessage) game.Result {
	d := [3]int{rng.Intn(6) + 1, rng.Intn(6) + 1, rng.Intn(6) + 1}
	sum := d[0] + d[1] + d[2]
	out := "xiu"
	if sum >= 11 {
		out = "tai"
	}
	return game.MarshalResult(Outcome{Dice: d, Sum: sum, Outcome: out})
}

func (Module) Settle(result game.Result, bet game.Bet) game.Payout {
	var o Outcome
	if err := json.Unmarshal(result.Raw, &o); err != nil {
		return game.Payout{}
	}
	switch bet.Market {
	case "tai", "xiu":
		if o.Outcome == bet.Market {
			return game.Payout{Amount: bet.Stake + bet.Stake} // 1:1
		}
	}
	return game.Payout{}
}
