package game

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/tatrancong028-sudo/casino/internal/store"
	"github.com/tatrancong028-sudo/casino/internal/wallet"
)

type Notifier interface {
	Broadcast(roomID, typ string, payload any)
	Send(userID uuid.UUID, typ string, payload any)
	Members(roomID string) []uuid.UUID
}

type Engine struct {
	Store   *store.Store
	Wallet  *wallet.Service
	Notify  Notifier
	Modules map[string]Module

	mu      sync.Mutex
	runners map[string]*runner
}

type runner struct {
	room  store.Room
	cfg   RoomConfig
	mod   Module
	mu    sync.Mutex
	round *store.Round
	pots  map[string]int64
}

type RoomState struct {
	RoomID          string           `json:"room_id"`
	Game            string           `json:"game"`
	RoundID         *uuid.UUID       `json:"round_id"`
	Seq             int64            `json:"seq"`
	Phase           string           `json:"phase"`
	BettingClosesAt *time.Time       `json:"betting_closes_at,omitempty"`
	Pots            map[string]int64 `json:"pots"`
	Result          json.RawMessage  `json:"result,omitempty"`
	Markets         []string         `json:"markets"`
	MinBet          int64            `json:"min_bet"`
	MaxBet          int64            `json:"max_bet"`
}

func NewEngine(st *store.Store, w *wallet.Service, n Notifier, modules map[string]Module) *Engine {
	return &Engine{
		Store:   st,
		Wallet:  w,
		Notify:  n,
		Modules: modules,
		runners: map[string]*runner{},
	}
}

func (e *Engine) Start(ctx context.Context) error {
	if err := e.recoverExpiredBetting(ctx); err != nil {
		return err
	}
	if err := e.recoverLocked(ctx); err != nil {
		return err
	}
	rooms, err := e.Store.ListOpenRooms(ctx)
	if err != nil {
		return err
	}
	for _, room := range rooms {
		if room.Game == "slot" {
			continue
		}
		mod, ok := e.Modules[room.Game]
		if !ok {
			slog.Error("no module for room", "room", room.ID, "game", room.Game)
			continue
		}
		rn := &runner{
			room: room,
			cfg:  ParseRoomConfig(room.Config),
			mod:  mod,
			pots: map[string]int64{},
		}
		e.mu.Lock()
		e.runners[room.ID] = rn
		e.mu.Unlock()
		go e.runRoom(ctx, rn)
	}
	return nil
}

func (e *Engine) getRunner(roomID string) *runner {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.runners[roomID]
}

func (e *Engine) Snapshot(roomID string) (RoomState, error) {
	rn := e.getRunner(roomID)
	if rn == nil {
		room, err := e.Store.GetRoom(context.Background(), roomID)
		if err != nil {
			return RoomState{}, err
		}
		cfg := ParseRoomConfig(room.Config)
		st := RoomState{
			RoomID:  room.ID,
			Game:    room.Game,
			Phase:   "closed",
			Pots:    map[string]int64{},
			Markets: []string{},
			MinBet:  cfg.MinBet,
			MaxBet:  cfg.MaxBet,
		}
		if mod, ok := e.Modules[room.Game]; ok {
			st.Markets = MarketIDs(mod)
		}
		return st, nil
	}
	rn.mu.Lock()
	defer rn.mu.Unlock()
	st := RoomState{
		RoomID:  rn.room.ID,
		Game:    rn.room.Game,
		Phase:   "idle",
		Pots:    copyPots(rn.pots),
		Markets: MarketIDs(rn.mod),
		MinBet:  rn.cfg.MinBet,
		MaxBet:  rn.cfg.MaxBet,
	}
	if rn.round != nil {
		id := rn.round.ID
		st.RoundID = &id
		st.Seq = rn.round.Seq
		st.Phase = rn.round.Phase
		t := rn.round.BettingClosesAt
		st.BettingClosesAt = &t
		st.Result = rn.round.Result
	}
	return st, nil
}

func (e *Engine) PlaceBet(ctx context.Context, userID uuid.UUID, roomID string, clientBetID uuid.UUID, market string, stake int64) (store.Bet, int64, error) {
	rn := e.getRunner(roomID)
	if rn == nil {
		return store.Bet{}, 0, Reject("phase_locked", "room is not open")
	}
	if !HasMarket(rn.mod, market) {
		return store.Bet{}, 0, ErrUnknownMarket
	}
	if !rn.cfg.StakeInRange(stake) {
		return store.Bet{}, 0, ErrStakeRange
	}

	var bet store.Bet
	var balance int64
	err := e.Store.WithTx(ctx, func(tx pgx.Tx) error {
		existing, err := e.Store.GetBetByClientID(ctx, tx, userID, clientBetID)
		if err == nil {
			bet = existing
			w, err := e.Store.GetWallet(ctx, userID)
			if err != nil {
				return err
			}
			balance = w.Balance
			return errDuplicateOK
		}
		if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		rn.mu.Lock()
		round := rn.round
		rn.mu.Unlock()
		if round == nil {
			return ErrPhaseLocked
		}
		r, err := e.Store.GetRoundTx(ctx, tx, round.ID, true)
		if err != nil {
			return err
		}
		if r.Phase != "betting" || !time.Now().Before(r.BettingClosesAt) {
			return ErrPhaseLocked
		}
		user, err := e.Store.GetUser(ctx, userID)
		if err != nil {
			return err
		}
		if user.Status == "locked" {
			return ErrUserLocked
		}
		betID := uuid.New()
		holdID := store.LedgerRequestID("bet_hold", clientBetID)
		held, _, err := e.Wallet.Hold(ctx, tx, userID, betID, holdID, stake)
		if err != nil {
			return mapWalletErr(err)
		}
		bet = store.Bet{
			ID:          betID,
			RoundID:     r.ID,
			UserID:      userID,
			ClientBetID: clientBetID,
			Market:      market,
			Stake:       stake,
			Status:      "held",
			Payout:      0,
		}
		bet, err = e.Store.InsertBet(ctx, tx, bet)
		if err != nil {
			if errors.Is(err, store.ErrConflict) {
				existing, err2 := e.Store.GetBetByClientID(ctx, tx, userID, clientBetID)
				if err2 != nil {
					return err2
				}
				bet = existing
				return errDuplicateOK
			}
			return err
		}
		balance = held.BalanceAfter
		return nil
	})
	if errors.Is(err, errDuplicateOK) {
		return bet, balance, nil
	}
	if err != nil {
		return store.Bet{}, 0, err
	}
	rn.mu.Lock()
	if rn.pots == nil {
		rn.pots = map[string]int64{}
	}
	rn.pots[market] += stake
	pots := copyPots(rn.pots)
	st := snapshotLocked(rn)
	rn.mu.Unlock()
	st.Pots = pots
	if e.Notify != nil {
		e.Notify.Broadcast(roomID, "room_state", st)
	}
	return bet, balance, nil
}

var errDuplicateOK = errors.New("duplicate ok")

func mapWalletErr(err error) error {
	switch {
	case errors.Is(err, store.ErrInsufficient):
		return ErrInsufficientFunds
	case errors.Is(err, store.ErrUserLocked):
		return ErrUserLocked
	default:
		return err
	}
}

func (e *Engine) runRoom(ctx context.Context, rn *runner) {
	slog.Info("room loop start", "room", rn.room.ID, "game", rn.room.Game)
	if err := e.resumeIfNeeded(ctx, rn); err != nil {
		slog.Error("resume room", "room", rn.room.ID, "err", err)
	}
	for {
		if ctx.Err() != nil {
			return
		}
		if err := e.playRound(ctx, rn); err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("round error", "room", rn.room.ID, "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}

func (e *Engine) resumeIfNeeded(ctx context.Context, rn *runner) error {
	latest, err := e.Store.LatestRound(ctx, rn.room.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	switch latest.Phase {
	case "betting":
		if time.Now().Before(latest.BettingClosesAt) {
			pots, _ := e.Store.MarketPots(ctx, latest.ID)
			rn.mu.Lock()
			rn.round = &latest
			rn.pots = pots
			rn.mu.Unlock()
			e.broadcastOpen(rn, latest)
			if err := sleepUntil(ctx, latest.BettingClosesAt); err != nil {
				return err
			}
			return e.lockAndSettle(ctx, rn, latest.ID, true)
		}
		return e.lockAndSettle(ctx, rn, latest.ID, false)
	case "locked":
		return e.settleRound(ctx, rn, latest, false)
	}
	return nil
}

func (e *Engine) playRound(ctx context.Context, rn *runner) error {
	var round store.Round
	err := e.Store.WithTx(ctx, func(tx pgx.Tx) error {
		seq, err := e.Store.NextSeq(ctx, tx, rn.room.ID)
		if err != nil {
			return err
		}
		round = store.Round{
			ID:              uuid.New(),
			RoomID:          rn.room.ID,
			Game:            rn.room.Game,
			Seq:             seq,
			Phase:           "betting",
			BettingClosesAt: time.Now().Add(time.Duration(rn.cfg.BettingSeconds) * time.Second),
		}
		round, err = e.Store.InsertRound(ctx, tx, round)
		return err
	})
	if err != nil {
		return err
	}
	rn.mu.Lock()
	rn.round = &round
	rn.pots = map[string]int64{}
	rn.mu.Unlock()
	e.broadcastOpen(rn, round)
	if err := sleepUntil(ctx, round.BettingClosesAt); err != nil {
		return err
	}
	return e.lockAndSettle(ctx, rn, round.ID, true)
}

func (e *Engine) lockAndSettle(ctx context.Context, rn *runner, roundID uuid.UUID, broadcast bool) error {
	rng := NewCryptoRand()
	result := rn.mod.Play(rng, rn.room.Config)
	var locked store.Round
	err := e.Store.WithTx(ctx, func(tx pgx.Tx) error {
		var err error
		locked, err = e.Store.LockRound(ctx, tx, roundID, result.Raw)
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, pgx.ErrNoRows) {
			cur, err2 := e.Store.GetRoundTx(ctx, tx, roundID, false)
			if err2 != nil {
				return err2
			}
			locked = cur
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	rn.mu.Lock()
	rn.round = &locked
	rn.mu.Unlock()
	if broadcast && e.Notify != nil {
		e.Notify.Broadcast(rn.room.ID, "round_locked", map[string]any{
			"room_id":  rn.room.ID,
			"round_id": locked.ID,
			"seq":      locked.Seq,
			"result":   json.RawMessage(locked.Result),
		})
	}
	return e.settleRound(ctx, rn, locked, broadcast)
}

// VoidRound refunds held bets (bet_refund) and marks the round voided.
// Only betting/locked rounds can be voided; settled rounds are rejected.
func (e *Engine) VoidRound(ctx context.Context, roundID uuid.UUID) (store.Round, []store.Bet, error) {
	round, err := e.Store.GetRound(ctx, roundID)
	if err != nil {
		return store.Round{}, nil, err
	}
	if round.Phase != "betting" && round.Phase != "locked" {
		return store.Round{}, nil, ErrRoundNotVoidable
	}
	result := json.RawMessage(`{"voided":true}`)
	var outBets []store.Bet
	var voided store.Round
	balances := map[uuid.UUID]int64{}
	err = e.Store.WithTx(ctx, func(tx pgx.Tx) error {
		cur, err := e.Store.GetRoundTx(ctx, tx, roundID, true)
		if err != nil {
			return err
		}
		if cur.Phase != "betting" && cur.Phase != "locked" {
			return ErrRoundNotVoidable
		}
		bets, err := e.Store.ListBetsForRound(ctx, tx, roundID)
		if err != nil {
			return err
		}
		outBets = make([]store.Bet, 0, len(bets))
		for _, b := range bets {
			if b.Status != "held" {
				outBets = append(outBets, b)
				continue
			}
			entry, _, err := e.Wallet.Refund(ctx, tx, b.UserID, b.ID, store.LedgerRequestID("bet_refund", b.ID), b.Stake)
			if err != nil {
				return err
			}
			if err := e.Store.UpdateBetVoid(ctx, tx, b.ID, b.Stake); err != nil {
				return err
			}
			b.Status = "void"
			b.Payout = b.Stake
			outBets = append(outBets, b)
			balances[b.UserID] = entry.BalanceAfter
		}
		voided, err = e.Store.MarkRoundVoided(ctx, tx, roundID, result)
		return err
	})
	if err != nil {
		return store.Round{}, nil, err
	}

	if rn := e.getRunner(round.RoomID); rn != nil {
		rn.mu.Lock()
		if rn.round != nil && rn.round.ID == roundID {
			rn.round = &voided
			rn.pots = map[string]int64{}
		}
		rn.mu.Unlock()
	}
	if e.Notify != nil {
		e.Notify.Broadcast(voided.RoomID, "round_voided", map[string]any{
			"room_id":  voided.RoomID,
			"round_id": voided.ID,
			"seq":      voided.Seq,
		})
		for uid, bal := range balances {
			e.Notify.Send(uid, "balance", map[string]any{"balance": bal})
		}
	}
	return voided, outBets, nil
}

func (e *Engine) settleRound(ctx context.Context, rn *runner, round store.Round, broadcast bool) error {
	if round.Phase == "settled" || round.Phase == "voided" {
		return nil
	}
	bets, err := e.Store.ListBetsForRound(ctx, nil, round.ID)
	if err != nil {
		return err
	}
	result := Result{Raw: round.Result}
	byUser := map[uuid.UUID][]store.Bet{}
	err = e.Store.WithTx(ctx, func(tx pgx.Tx) error {
		for _, b := range bets {
			if b.Status != "held" {
				byUser[b.UserID] = append(byUser[b.UserID], b)
				continue
			}
			gross := rn.mod.Settle(result, Bet{Market: b.Market, Stake: b.Stake}).Amount
			net := ApplyRake(b.Stake, gross, rn.cfg.RakeBPS)
			status := "lost"
			payout := int64(0)
			if net == b.Stake && gross == b.Stake {
				status = "refunded"
				payout = b.Stake
				if _, _, err := e.Wallet.Refund(ctx, tx, b.UserID, b.ID, store.LedgerRequestID("bet_refund", b.ID), b.Stake); err != nil {
					return err
				}
			} else if net > 0 {
				status = "won"
				payout = net
				if _, _, err := e.Wallet.Win(ctx, tx, b.UserID, b.ID, store.LedgerRequestID("bet_win", b.ID), net); err != nil {
					return err
				}
			}
			if err := e.Store.UpdateBetSettle(ctx, tx, b.ID, status, payout); err != nil {
				return err
			}
			b.Status = status
			b.Payout = payout
			byUser[b.UserID] = append(byUser[b.UserID], b)
		}
		return e.Store.MarkRoundSettled(ctx, tx, round.ID)
	})
	if err != nil {
		return err
	}
	round.Phase = "settled"
	now := time.Now()
	round.SettledAt = &now
	rn.mu.Lock()
	rn.round = &round
	pots := copyPots(rn.pots)
	rn.mu.Unlock()

	if broadcast && e.Notify != nil {
		members := uniqMembers(e.Notify.Members(rn.room.ID), byUser)
		for _, uid := range members {
			w, err := e.Store.GetWallet(ctx, uid)
			bal := int64(0)
			if err == nil {
				bal = w.Balance
			}
			mine := byUser[uid]
			if mine == nil {
				mine = []store.Bet{}
			}
			var total int64
			for _, b := range mine {
				total += b.Payout
			}
			e.Notify.Send(uid, "round_settled", map[string]any{
				"room_id":      rn.room.ID,
				"round_id":     round.ID,
				"seq":          round.Seq,
				"result":       json.RawMessage(round.Result),
				"pots":         pots,
				"bets":         mine,
				"payout_total": total,
				"balance":      bal,
			})
		}
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(rn.cfg.IntermissionSeconds) * time.Second):
		return nil
	}
}

func (e *Engine) recoverLocked(ctx context.Context) error {
	rounds, err := e.Store.LockedUnsettledRounds(ctx)
	if err != nil {
		return err
	}
	for _, r := range rounds {
		mod, ok := e.Modules[r.Game]
		if !ok {
			continue
		}
		room, err := e.Store.GetRoom(ctx, r.RoomID)
		if err != nil {
			return err
		}
		rn := &runner{room: room, cfg: ParseRoomConfig(room.Config), mod: mod, pots: map[string]int64{}}
		slog.Info("recover locked round", "room", r.RoomID, "seq", r.Seq)
		if err := e.settleRound(ctx, rn, r, false); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) recoverExpiredBetting(ctx context.Context) error {
	rounds, err := e.Store.ExpiredBettingRounds(ctx)
	if err != nil {
		return err
	}
	for _, r := range rounds {
		mod, ok := e.Modules[r.Game]
		if !ok {
			continue
		}
		room, err := e.Store.GetRoom(ctx, r.RoomID)
		if err != nil {
			return err
		}
		rn := &runner{room: room, cfg: ParseRoomConfig(room.Config), mod: mod, pots: map[string]int64{}}
		slog.Info("recover expired betting round", "room", r.RoomID, "seq", r.Seq)
		if err := e.lockAndSettle(ctx, rn, r.ID, false); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) broadcastOpen(rn *runner, round store.Round) {
	if e.Notify == nil {
		return
	}
	e.Notify.Broadcast(rn.room.ID, "round_open", map[string]any{
		"room_id":           rn.room.ID,
		"round_id":          round.ID,
		"seq":               round.Seq,
		"game":              rn.room.Game,
		"betting_closes_at": round.BettingClosesAt,
		"markets":           MarketIDs(rn.mod),
		"min_bet":           rn.cfg.MinBet,
		"max_bet":           rn.cfg.MaxBet,
	})
	st, _ := e.Snapshot(rn.room.ID)
	e.Notify.Broadcast(rn.room.ID, "room_state", st)
}

func sleepUntil(ctx context.Context, t time.Time) error {
	d := time.Until(t)
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func copyPots(in map[string]int64) map[string]int64 {
	out := make(map[string]int64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func snapshotLocked(rn *runner) RoomState {
	st := RoomState{
		RoomID:  rn.room.ID,
		Game:    rn.room.Game,
		Phase:   "idle",
		Pots:    copyPots(rn.pots),
		Markets: MarketIDs(rn.mod),
		MinBet:  rn.cfg.MinBet,
		MaxBet:  rn.cfg.MaxBet,
	}
	if rn.round != nil {
		id := rn.round.ID
		st.RoundID = &id
		st.Seq = rn.round.Seq
		st.Phase = rn.round.Phase
		t := rn.round.BettingClosesAt
		st.BettingClosesAt = &t
		st.Result = rn.round.Result
	}
	return st
}

func uniqMembers(online []uuid.UUID, byUser map[uuid.UUID][]store.Bet) []uuid.UUID {
	seen := map[uuid.UUID]struct{}{}
	var out []uuid.UUID
	add := func(id uuid.UUID) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, id := range online {
		add(id)
	}
	for id := range byUser {
		add(id)
	}
	return out
}
