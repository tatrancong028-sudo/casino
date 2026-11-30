package taixiu

import (
	"encoding/json"
	"math/rand"
	"testing"

	"github.com/tatrancong028-sudo/casino/internal/game"
)

func TestTriplePaysBySum(t *testing.T) {
	mod := New()
	three := game.MarshalResult(Outcome{Dice: [3]int{1, 1, 1}, Sum: 3, Outcome: "xiu"})
	eighteen := game.MarshalResult(Outcome{Dice: [3]int{6, 6, 6}, Sum: 18, Outcome: "tai"})

	if p := mod.Settle(three, game.Bet{Market: "xiu", Stake: 100}); p.Amount != 200 {
		t.Fatalf("3 should pay xiu, got %d", p.Amount)
	}
	if p := mod.Settle(three, game.Bet{Market: "tai", Stake: 100}); p.Amount != 0 {
		t.Fatalf("3 should lose tai, got %d", p.Amount)
	}
	if p := mod.Settle(eighteen, game.Bet{Market: "tai", Stake: 100}); p.Amount != 200 {
		t.Fatalf("18 should pay tai, got %d", p.Amount)
	}
}

func TestPlayBounds(t *testing.T) {
	mod := New()
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 200; i++ {
		res := mod.Play(rng, nil)
		var o Outcome
		if err := json.Unmarshal(res.Raw, &o); err != nil {
			t.Fatal(err)
		}
		if o.Sum < 3 || o.Sum > 18 {
			t.Fatalf("sum %d", o.Sum)
		}
		want := "xiu"
		if o.Sum >= 11 {
			want = "tai"
		}
		if o.Outcome != want {
			t.Fatalf("outcome %s want %s", o.Outcome, want)
		}
	}
}
