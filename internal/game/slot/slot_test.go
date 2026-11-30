package slot

import (
	"math/rand"
	"testing"
)

func TestEvalFiveWilds(t *testing.T) {
	var reels [5][3]string
	for r := 0; r < 5; r++ {
		reels[r][1] = "W"
	}
	cfg := DefaultConfig()
	sym, n, m := evalLine(reels, cfg.Paylines[0], cfg.Paytable)
	if sym != "W" || n != 5 || m != 1550 {
		t.Fatalf("wilds %s %d %d", sym, n, m)
	}
}

func TestEvalWildsHelpCherry(t *testing.T) {
	var reels [5][3]string
	reels[0][1], reels[1][1], reels[2][1] = "C", "W", "C"
	reels[3][1], reels[4][1] = "7", "C"
	cfg := DefaultConfig()
	sym, n, m := evalLine(reels, cfg.Paylines[0], cfg.Paytable)
	if sym != "C" || n != 3 || m != 5 {
		t.Fatalf("got %s n=%d m=%d", sym, n, m)
	}
}

func TestSpinStakeRange(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	if _, err := Spin(rng, DefaultConfig(), 10, 5); err == nil {
		t.Fatal("expected range error")
	}
	res, err := Spin(rng, DefaultConfig(), 1000, 5)
	if err != nil {
		t.Fatal(err)
	}
	if res.SeedID == "" {
		t.Fatal("missing seed_id")
	}
}

func TestEmpiricalRTPNearTarget(t *testing.T) {
	if testing.Short() {
		t.Skip("skip long RTP sample")
	}
	rng := rand.New(rand.NewSource(42))
	cfg := DefaultConfig()
	const n = 200_000
	const stake int64 = 1000
	var returned int64
	for i := 0; i < n; i++ {
		res, err := Spin(rng, cfg, stake, 5)
		if err != nil {
			t.Fatal(err)
		}
		returned += res.Payout
	}
	rtp := float64(returned) / float64(int64(n)*stake)
	t.Logf("empirical RTP=%.4f (target 0.94)", rtp)
	if rtp < 0.85 || rtp > 1.10 {
		t.Fatalf("RTP %.4f far from 0.94; retune weights", rtp)
	}
}
