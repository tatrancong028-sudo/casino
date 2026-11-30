package slot

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/tatrancong028-sudo/casino/internal/game"
	"github.com/tatrancong028-sudo/casino/internal/store"
	"github.com/tatrancong028-sudo/casino/internal/wallet"
)

const RoomID = "slot:http"

type Service struct {
	Store  *store.Store
	Wallet *wallet.Service
}

type SpinReply struct {
	RoundID  uuid.UUID    `json:"round_id"`
	Bet      store.Bet    `json:"bet"`
	Balance  int64        `json:"balance"`
	Reels    [5][3]string `json:"reels"`
	SeedID   string       `json:"seed_id"`
	Paylines []LineWin    `json:"paylines"`
	Payout   int64        `json:"payout"`
}

func (s *Service) Spin(ctx context.Context, userID, clientBetID uuid.UUID, stake int64, lines int) (SpinReply, error) {
	room, err := s.Store.GetRoom(ctx, RoomID)
	if err != nil {
		return SpinReply{}, err
	}
	cfg := ParseConfig(room.Config)
	if lines <= 0 {
		lines = DefaultLines
	}

	user, err := s.Store.GetUser(ctx, userID)
	if err != nil {
		return SpinReply{}, err
	}
	if user.Status == "locked" {
		return SpinReply{}, game.ErrUserLocked
	}

	var reply SpinReply
	err = s.Store.WithTx(ctx, func(tx pgx.Tx) error {
		existing, err := s.Store.GetBetByClientID(ctx, tx, userID, clientBetID)
		if err == nil {
			round, err := s.Store.GetRoundTx(ctx, tx, existing.RoundID, false)
			if err != nil {
				return err
			}
			var spin SpinResult
			if err := json.Unmarshal(round.Result, &spin); err != nil {
				return err
			}
			w, err := s.Store.GetWalletTx(ctx, tx, userID)
			if err != nil {
				return err
			}
			reply = SpinReply{
				RoundID:  round.ID,
				Bet:      existing,
				Balance:  w.Balance,
				Reels:    spin.Reels,
				SeedID:   spin.SeedID,
				Paylines: spin.Paylines,
				Payout:   spin.Payout,
			}
			return nil
		}
		if !errors.Is(err, store.ErrNotFound) {
			return err
		}

		rng := game.NewCryptoRand()
		spin, err := Spin(rng, cfg, stake, lines)
		if err != nil {
			return err
		}
		seq, err := s.Store.NextSeq(ctx, tx, RoomID)
		if err != nil {
			return err
		}
		round := store.Round{
			ID:              uuid.New(),
			RoomID:          RoomID,
			Game:            "slot",
			Seq:             seq,
			Phase:           "locked",
			Result:          game.MustRaw(spin),
			BettingClosesAt: time.Now(),
		}
		round, err = s.Store.InsertRound(ctx, tx, round)
		if err != nil {
			return err
		}
		betID := uuid.New()
		held, _, err := s.Wallet.Hold(ctx, tx, userID, betID, store.LedgerRequestID("bet_hold", clientBetID), stake)
		if err != nil {
			return mapWallet(err)
		}
		bet := store.Bet{
			ID:          betID,
			RoundID:     round.ID,
			UserID:      userID,
			ClientBetID: clientBetID,
			Market:      "spin",
			Stake:       stake,
			Status:      "held",
		}
		bet, err = s.Store.InsertBet(ctx, tx, bet)
		if err != nil {
			return err
		}
		balance := held.BalanceAfter
		status := "lost"
		payout := spin.Payout
		if payout > 0 {
			status = "won"
			win, _, err := s.Wallet.Win(ctx, tx, userID, bet.ID, store.LedgerRequestID("bet_win", bet.ID), payout)
			if err != nil {
				return err
			}
			balance = win.BalanceAfter
		}
		if err := s.Store.UpdateBetSettle(ctx, tx, bet.ID, status, payout); err != nil {
			return err
		}
		if err := s.Store.MarkRoundSettled(ctx, tx, round.ID); err != nil {
			return err
		}
		bet.Status = status
		bet.Payout = payout
		reply = SpinReply{
			RoundID:  round.ID,
			Bet:      bet,
			Balance:  balance,
			Reels:    spin.Reels,
			SeedID:   spin.SeedID,
			Paylines: spin.Paylines,
			Payout:   spin.Payout,
		}
		return nil
	})
	return reply, err
}

func mapWallet(err error) error {
	switch {
	case errors.Is(err, store.ErrInsufficient):
		return game.ErrInsufficientFunds
	case errors.Is(err, store.ErrUserLocked):
		return game.ErrUserLocked
	default:
		return err
	}
}
