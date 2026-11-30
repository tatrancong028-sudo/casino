package game

// ApplyRake implements the locked net formula:
//
//	stake + floor((gross - stake) * (10000 - rake_bps) / 10000)
//
// Push (gross == stake) and loss (gross == 0) are returned unchanged.
func ApplyRake(stake, gross int64, rakeBPS int) int64 {
	if gross <= stake {
		return gross
	}
	if rakeBPS <= 0 {
		return gross
	}
	if rakeBPS > 10000 {
		rakeBPS = 10000
	}
	profit := gross - stake
	netProfit := profit * int64(10000-rakeBPS) / 10000
	return stake + netProfit
}
