package slot

import (
	"encoding/json"
	"math/rand"

	"github.com/google/uuid"
	"github.com/tatrancong028-sudo/casino/internal/game"
)

const (
	DefaultMinBet int64 = 1000
	DefaultMaxBet int64 = 100000
	DefaultLines  int   = 5
	Reels         int   = 5
	Rows          int   = 3
)

type Config struct {
	MinBet   int64                       `json:"min_bet"`
	MaxBet   int64                       `json:"max_bet"`
	RTPBps   int                         `json:"rtp_bps"`
	Weights  map[string]int              `json:"weights"`
	Paytable map[string]map[string]int64 `json:"paytable"`
	Paylines [][]int                     `json:"paylines"`
}

func DefaultConfig() Config {
	return Config{
		MinBet: DefaultMinBet,
		MaxBet: DefaultMaxBet,
		RTPBps: 9400,
		Weights: map[string]int{
			"W": 2, "7": 4, "B": 6, "P": 9, "O": 12, "L": 15, "C": 16,
		},
		Paytable: map[string]map[string]int64{
			"W": {"3": 124, "4": 388, "5": 1550},
			"7": {"3": 62, "4": 186, "5": 620},
			"B": {"3": 31, "4": 93, "5": 279},
			"P": {"3": 19, "4": 56, "5": 155},
			"O": {"3": 12, "4": 37, "5": 99},
			"L": {"3": 8, "4": 22, "5": 56},
			"C": {"3": 5, "4": 12, "5": 31},
		},
		Paylines: [][]int{
			{1, 1, 1, 1, 1},
			{0, 0, 0, 0, 0},
			{2, 2, 2, 2, 2},
			{0, 1, 2, 1, 0},
			{2, 1, 0, 1, 2},
		},
	}
}

func ParseConfig(raw json.RawMessage) Config {
	cfg := DefaultConfig()
	if len(raw) == 0 {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	if cfg.MinBet <= 0 {
		cfg.MinBet = DefaultMinBet
	}
	if cfg.MaxBet < cfg.MinBet {
		cfg.MaxBet = DefaultMaxBet
	}
	if len(cfg.Paylines) == 0 {
		cfg.Paylines = DefaultConfig().Paylines
	}
	if len(cfg.Weights) == 0 {
		cfg.Weights = DefaultConfig().Weights
	}
	if len(cfg.Paytable) == 0 {
		cfg.Paytable = DefaultConfig().Paytable
	}
	return cfg
}

type LineWin struct {
	Line       int    `json:"line"`
	Symbol     string `json:"symbol"`
	Count      int    `json:"count"`
	Multiplier int64  `json:"multiplier"`
	Payout     int64  `json:"payout"`
}

type SpinResult struct {
	Reels    [5][3]string `json:"reels"`
	SeedID   string       `json:"seed_id"`
	Paylines []LineWin    `json:"paylines"`
	Payout   int64        `json:"payout"`
}

func Spin(rng *rand.Rand, cfg Config, stake int64, lines int) (SpinResult, error) {
	if lines <= 0 {
		lines = DefaultLines
	}
	if lines > len(cfg.Paylines) {
		return SpinResult{}, game.Reject("stake_out_of_range", "too many lines")
	}
	if stake < cfg.MinBet || stake > cfg.MaxBet {
		return SpinResult{}, game.ErrStakeRange
	}
	if stake%int64(lines) != 0 {
		return SpinResult{}, game.Reject("stake_out_of_range", "stake must divide evenly across lines")
	}
	lineStake := stake / int64(lines)

	var reels [5][3]string
	for r := 0; r < Reels; r++ {
		for row := 0; row < Rows; row++ {
			reels[r][row] = pick(rng, cfg.Weights)
		}
	}

	out := SpinResult{
		Reels:  reels,
		SeedID: uuid.NewString(),
	}
	for i := 0; i < lines; i++ {
		sym, n, mult := evalLine(reels, cfg.Paylines[i], cfg.Paytable)
		if mult <= 0 {
			continue
		}
		pay := lineStake * mult
		out.Paylines = append(out.Paylines, LineWin{
			Line:       i + 1,
			Symbol:     sym,
			Count:      n,
			Multiplier: mult,
			Payout:     pay,
		})
		out.Payout += pay
	}
	return out, nil
}

func evalLine(reels [5][3]string, line []int, table map[string]map[string]int64) (string, int, int64) {
	syms := make([]string, 5)
	for i := 0; i < 5; i++ {
		row := 1
		if i < len(line) {
			row = line[i]
		}
		if row < 0 || row >= Rows {
			row = 1
		}
		syms[i] = reels[i][row]
	}
	paySym := ""
	count := 0
	for i := 0; i < 5; i++ {
		s := syms[i]
		if s == "W" {
			count++
			continue
		}
		if paySym == "" {
			paySym = s
			count++
			continue
		}
		if s == paySym {
			count++
			continue
		}
		break
	}
	if paySym == "" {
		paySym = "W"
	}
	if count < 3 {
		return paySym, count, 0
	}
	mult := table[paySym][itoa(count)]
	return paySym, count, mult
}

func itoa(n int) string {
	switch n {
	case 3:
		return "3"
	case 4:
		return "4"
	case 5:
		return "5"
	default:
		return "0"
	}
}

func pick(rng *rand.Rand, weights map[string]int) string {
	total := 0
	for _, w := range weights {
		if w > 0 {
			total += w
		}
	}
	if total <= 0 {
		return "C"
	}
	x := rng.Intn(total)
	// Stable order for tests: C L O P B 7 W is not required, but map iteration
	// is randomized. Sort by a fixed key order.
	order := []string{"W", "7", "B", "P", "O", "L", "C"}
	seen := map[string]bool{}
	for _, k := range order {
		w := weights[k]
		if w <= 0 {
			continue
		}
		seen[k] = true
		if x < w {
			return k
		}
		x -= w
	}
	for k, w := range weights {
		if seen[k] || w <= 0 {
			continue
		}
		if x < w {
			return k
		}
		x -= w
	}
	return "C"
}
