package xocdia

import (
	"encoding/json"
	"math/rand"
	"strconv"
	"strings"

	"github.com/tatrancong028-sudo/casino/internal/game"
)

var defaultOdds = map[string]int64{
	"chan":  1,
	"le":    1,
	"red_0": 15,
	"red_1": 3,
	"red_2": 2,
	"red_3": 3,
	"red_4": 15,
}

type Module struct{}

func New() Module { return Module{} }

func (Module) Markets() []game.Market {
	return []game.Market{
		{ID: "chan", Odds: 1},
		{ID: "le", Odds: 1},
		{ID: "red_0", Odds: 15},
		{ID: "red_1", Odds: 3},
		{ID: "red_2", Odds: 2},
		{ID: "red_3", Odds: 3},
		{ID: "red_4", Odds: 15},
	}
}

type Outcome struct {
	Discs   [4]int `json:"discs"`
	Red     int    `json:"red"`
	Outcome string `json:"outcome"`
}

func (Module) Play(rng *rand.Rand, _ json.RawMessage) game.Result {
	var discs [4]int
	red := 0
	for i := 0; i < 4; i++ {
		discs[i] = rng.Intn(2)
		red += discs[i]
	}
	out := "chan"
	if red%2 == 1 {
		out = "le"
	}
	return game.MarshalResult(Outcome{Discs: discs, Red: red, Outcome: out})
}

func (Module) Settle(result game.Result, bet game.Bet) game.Payout {
	var o Outcome
	if err := json.Unmarshal(result.Raw, &o); err != nil {
		return game.Payout{}
	}
	switch bet.Market {
	case "chan", "le":
		if o.Outcome == bet.Market {
			return game.Payout{Amount: bet.Stake + bet.Stake}
		}
	default:
		if strings.HasPrefix(bet.Market, "red_") {
			n, err := strconv.Atoi(strings.TrimPrefix(bet.Market, "red_"))
			if err != nil || n != o.Red {
				return game.Payout{}
			}
			odds, ok := defaultOdds[bet.Market]
			if !ok {
				return game.Payout{}
			}
			return game.Payout{Amount: bet.Stake + odds*bet.Stake}
		}
	}
	return game.Payout{}
}
