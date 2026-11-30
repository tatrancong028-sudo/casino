package baccarat

import (
	"encoding/json"
	"math/rand"

	"github.com/tatrancong028-sudo/casino/internal/game"
)

type Module struct{}

func New() Module { return Module{} }

func (Module) Markets() []game.Market {
	return []game.Market{
		{ID: "player", Odds: 1},
		{ID: "banker", Odds: 1},
		{ID: "tie", Odds: 8},
	}
}

type Card struct {
	Rank int    `json:"rank"` // 1=A .. 13=K
	Suit string `json:"suit"`
	Code string `json:"code"`
}

func (c Card) Value() int {
	if c.Rank >= 10 {
		return 0
	}
	return c.Rank
}

type Outcome struct {
	Player      []Card `json:"player"`
	Banker      []Card `json:"banker"`
	PlayerTotal int    `json:"player_total"`
	BankerTotal int    `json:"banker_total"`
	Outcome     string `json:"outcome"`
}

var suits = []string{"s", "h", "d", "c"}

func newCard(rank, suit int) Card {
	names := []string{"", "A", "2", "3", "4", "5", "6", "7", "8", "9", "T", "J", "Q", "K"}
	c := Card{Rank: rank, Suit: suits[suit], Code: names[rank] + suits[suit]}
	return c
}

func (Module) Play(rng *rand.Rand, _ json.RawMessage) game.Result {
	deck := make([]Card, 0, 8*52)
	for d := 0; d < 8; d++ {
		for s := 0; s < 4; s++ {
			for r := 1; r <= 13; r++ {
				deck = append(deck, newCard(r, s))
			}
		}
	}
	rng.Shuffle(len(deck), func(i, j int) { deck[i], deck[j] = deck[j], deck[i] })
	player := []Card{deck[0], deck[2]}
	banker := []Card{deck[1], deck[3]}
	next := 4
	draw := func() Card {
		c := deck[next]
		next++
		return c
	}
	out := Resolve(player, banker, draw)
	return game.MarshalResult(out)
}

// Resolve applies standard baccarat third-card rules. draw is only used when
// a third card is required (tests pass a scripted drawer).
func Resolve(player, banker []Card, draw func() Card) Outcome {
	pt := total(player)
	bt := total(banker)
	if pt >= 8 || bt >= 8 {
		return finish(player, banker)
	}
	playerDrew := false
	var p3 Card
	if pt <= 5 {
		p3 = draw()
		player = append(player, p3)
		playerDrew = true
		pt = total(player)
	}
	if !playerDrew {
		if bt <= 5 {
			banker = append(banker, draw())
		}
		return finish(player, banker)
	}
	if bankerDraws(bt, p3.Value()) {
		banker = append(banker, draw())
	}
	return finish(player, banker)
}

func bankerDraws(bankerTotal, playerThird int) bool {
	switch bankerTotal {
	case 0, 1, 2:
		return true
	case 3:
		return playerThird != 8
	case 4:
		return playerThird >= 2 && playerThird <= 7
	case 5:
		return playerThird >= 4 && playerThird <= 7
	case 6:
		return playerThird == 6 || playerThird == 7
	default:
		return false
	}
}

func total(cards []Card) int {
	s := 0
	for _, c := range cards {
		s += c.Value()
	}
	return s % 10
}

func finish(player, banker []Card) Outcome {
	pt := total(player)
	bt := total(banker)
	out := "tie"
	if pt > bt {
		out = "player"
	} else if bt > pt {
		out = "banker"
	}
	return Outcome{
		Player:      player,
		Banker:      banker,
		PlayerTotal: pt,
		BankerTotal: bt,
		Outcome:     out,
	}
}

func (Module) Settle(result game.Result, bet game.Bet) game.Payout {
	var o Outcome
	if err := json.Unmarshal(result.Raw, &o); err != nil {
		return game.Payout{}
	}
	switch bet.Market {
	case "tie":
		if o.Outcome == "tie" {
			return game.Payout{Amount: bet.Stake + 8*bet.Stake}
		}
		return game.Payout{}
	case "player":
		if o.Outcome == "player" {
			return game.Payout{Amount: bet.Stake + bet.Stake}
		}
		if o.Outcome == "tie" {
			return game.Payout{Amount: bet.Stake} // tie_push
		}
	case "banker":
		if o.Outcome == "banker" {
			profit := bet.Stake
			commission := profit * 500 / 10000 // 5%, floor
			return game.Payout{Amount: bet.Stake + profit - commission}
		}
		if o.Outcome == "tie" {
			return game.Payout{Amount: bet.Stake}
		}
	}
	return game.Payout{}
}
