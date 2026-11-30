package game

import "testing"

func TestApplyRake(t *testing.T) {
	cases := []struct {
		stake, gross int64
		bps          int
		want         int64
	}{
		{100, 200, 200, 198},
		{1000, 2000, 200, 1980},
		{100, 200, 0, 200},
		{100, 100, 200, 100},
		{100, 0, 200, 0},
		{1, 2, 200, 1},
	}
	for _, tc := range cases {
		if got := ApplyRake(tc.stake, tc.gross, tc.bps); got != tc.want {
			t.Fatalf("ApplyRake(%d,%d,%d)=%d want %d", tc.stake, tc.gross, tc.bps, got, tc.want)
		}
	}
}
