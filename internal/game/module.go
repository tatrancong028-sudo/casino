package game

import (
	"encoding/json"
	"math/rand"
)

type Market struct {
	ID   string `json:"id"`
	Odds int64  `json:"odds"` // N means N:1 profit
}

// Result is the JSON blob stored on rounds.result after lock.
type Result struct {
	Raw json.RawMessage
}

// Bet is the settle input for a single wager.
type Bet struct {
	Market string
	Stake  int64
}

// Payout.Amount is the gross amount returned to the wallet before room rake
// (stake + profit). Zero means a loss. Equal to stake means a push/refund.
type Payout struct {
	Amount int64
}

// Module is the contract for a table game. Adding a new betting game is a
// package that implements this plus an open rooms row.
type Module interface {
	Markets() []Market
	Play(rng *rand.Rand, cfg json.RawMessage) Result
	Settle(result Result, bet Bet) Payout
}

func MarshalResult(v any) Result {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return Result{Raw: b}
}
