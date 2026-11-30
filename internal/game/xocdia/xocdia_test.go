package xocdia

import (
	"testing"

	"github.com/tatrancong028-sudo/casino/internal/game"
)

func TestChanLeAndRed(t *testing.T) {
	mod := New()
	three := game.MarshalResult(Outcome{Discs: [4]int{1, 1, 1, 0}, Red: 3, Outcome: "le"})
	if p := mod.Settle(three, game.Bet{Market: "le", Stake: 100}); p.Amount != 200 {
		t.Fatalf("le %d", p.Amount)
	}
	if p := mod.Settle(three, game.Bet{Market: "chan", Stake: 100}); p.Amount != 0 {
		t.Fatalf("chan %d", p.Amount)
	}
	if p := mod.Settle(three, game.Bet{Market: "red_3", Stake: 100}); p.Amount != 400 {
		t.Fatalf("red_3 3:1 %d", p.Amount)
	}
	zero := game.MarshalResult(Outcome{Discs: [4]int{0, 0, 0, 0}, Red: 0, Outcome: "chan"})
	if p := mod.Settle(zero, game.Bet{Market: "red_0", Stake: 100}); p.Amount != 1600 {
		t.Fatalf("red_0 15:1 %d", p.Amount)
	}
	if p := mod.Settle(zero, game.Bet{Market: "chan", Stake: 100}); p.Amount != 200 {
		t.Fatalf("0 red is chan %d", p.Amount)
	}
}
