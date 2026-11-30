package baccarat

import (
	"testing"

	"github.com/tatrancong028-sudo/casino/internal/game"
)

func c(rank int) Card { return newCard(rank, 0) }

func TestNaturals(t *testing.T) {
	// Player 9, banker 7: natural, no draw, player wins.
	drew := false
	out := Resolve([]Card{c(4), c(5)}, []Card{c(10), c(7)}, func() Card {
		drew = true
		return c(2)
	})
	if drew {
		t.Fatal("natural must not draw")
	}
	if out.Outcome != "player" || out.PlayerTotal != 9 || out.BankerTotal != 7 {
		t.Fatalf("%+v", out)
	}
}

func TestPlayerStandBankerDraw(t *testing.T) {
	// Player 6 (stand), banker 4 (draws because player stood and banker <= 5).
	var drawn []int
	out := Resolve([]Card{c(3), c(3)}, []Card{c(2), c(2)}, func() Card {
		drawn = append(drawn, 9)
		return c(9)
	})
	if len(drawn) != 1 {
		t.Fatalf("banker should draw once, got %v", drawn)
	}
	if len(out.Player) != 2 || len(out.Banker) != 3 {
		t.Fatalf("cards P=%d B=%d", len(out.Player), len(out.Banker))
	}
	if out.BankerTotal != 3 { // 4 + 9 = 13 → 3
		t.Fatalf("banker total %d", out.BankerTotal)
	}
}

func TestBankerTableauThreeVsEight(t *testing.T) {
	// Player draws 8, banker has 3: banker stands.
	seq := []Card{c(8)}
	out := Resolve([]Card{c(2), c(2)}, []Card{c(1), c(2)}, func() Card {
		if len(seq) == 0 {
			t.Fatal("unexpected extra draw")
		}
		x := seq[0]
		seq = seq[1:]
		return x
	})
	if len(out.Banker) != 2 {
		t.Fatalf("banker should stand, cards=%v", out.Banker)
	}
	if out.PlayerTotal != 2 { // 4 + 8 = 12 → 2
		t.Fatalf("player total %d", out.PlayerTotal)
	}
}

func TestSettleTiePushAndBankerCommission(t *testing.T) {
	mod := New()
	tie := game.MarshalResult(Outcome{Outcome: "tie", PlayerTotal: 1, BankerTotal: 1})
	if p := mod.Settle(tie, game.Bet{Market: "player", Stake: 100}); p.Amount != 100 {
		t.Fatalf("player push %d", p.Amount)
	}
	if p := mod.Settle(tie, game.Bet{Market: "banker", Stake: 100}); p.Amount != 100 {
		t.Fatalf("banker push %d", p.Amount)
	}
	if p := mod.Settle(tie, game.Bet{Market: "tie", Stake: 100}); p.Amount != 900 {
		t.Fatalf("tie 8:1 %d", p.Amount)
	}
	banker := game.MarshalResult(Outcome{Outcome: "banker", PlayerTotal: 1, BankerTotal: 2})
	if p := mod.Settle(banker, game.Bet{Market: "banker", Stake: 100}); p.Amount != 195 {
		t.Fatalf("banker 5%% commission %d", p.Amount)
	}
	if p := mod.Settle(banker, game.Bet{Market: "player", Stake: 100}); p.Amount != 0 {
		t.Fatalf("player lose %d", p.Amount)
	}
}
