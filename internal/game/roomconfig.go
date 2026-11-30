package game

import "encoding/json"

type RoomConfig struct {
	MinBet              int64            `json:"min_bet"`
	MaxBet              int64            `json:"max_bet"`
	BettingSeconds      int              `json:"betting_seconds"`
	IntermissionSeconds int              `json:"intermission_seconds"`
	RakeBPS             int              `json:"rake_bps"`
	BankerCommissionBPS int              `json:"banker_commission_bps"`
	TieOdds             int64            `json:"tie_odds"`
	TiePush             bool             `json:"tie_push"`
	Payouts             map[string]int64 `json:"payouts"`
	RTPBps              int              `json:"rtp_bps"`
}

func ParseRoomConfig(raw json.RawMessage) RoomConfig {
	cfg := RoomConfig{
		MinBet:              1000,
		MaxBet:              10_000_000,
		BettingSeconds:      30,
		IntermissionSeconds: 5,
		TieOdds:             8,
		TiePush:             true,
		BankerCommissionBPS: 500,
		Payouts:             map[string]int64{},
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.MinBet <= 0 {
		cfg.MinBet = 1000
	}
	if cfg.MaxBet < cfg.MinBet {
		cfg.MaxBet = cfg.MinBet
	}
	if cfg.BettingSeconds <= 0 {
		cfg.BettingSeconds = 30
	}
	if cfg.IntermissionSeconds < 0 {
		cfg.IntermissionSeconds = 0
	}
	return cfg
}

func (c RoomConfig) StakeInRange(stake int64) bool {
	return stake >= c.MinBet && stake <= c.MaxBet
}
