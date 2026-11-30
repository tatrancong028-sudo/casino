package wallet

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/tatrancong028-sudo/casino/internal/store"
)

var (
	ErrAmount       = errors.New("amount must be positive")
	ErrInsufficient = store.ErrInsufficient
	ErrUserLocked   = store.ErrUserLocked
	ErrNotFound     = store.ErrNotFound
)

type Service struct {
	Store *store.Store
}

func New(st *store.Store) *Service {
	return &Service{Store: st}
}

func (s *Service) Credit(ctx context.Context, userID uuid.UUID, amount int64, requestID uuid.UUID, note string) (store.LedgerEntry, bool, error) {
	if amount <= 0 {
		return store.LedgerEntry{}, false, ErrAmount
	}
	return s.Store.ApplyLedger(ctx, nil, store.ApplyLedgerParams{
		UserID:      userID,
		Delta:       amount,
		Type:        "admin_credit",
		RefType:     "admin_request",
		RefID:       requestID,
		RequestID:   requestID,
		Note:        note,
		AllowLocked: true,
	})
}

func (s *Service) Debit(ctx context.Context, userID uuid.UUID, amount int64, requestID uuid.UUID, note string) (store.LedgerEntry, bool, error) {
	if amount <= 0 {
		return store.LedgerEntry{}, false, ErrAmount
	}
	return s.Store.ApplyLedger(ctx, nil, store.ApplyLedgerParams{
		UserID:      userID,
		Delta:       -amount,
		Type:        "admin_debit",
		RefType:     "admin_request",
		RefID:       requestID,
		RequestID:   requestID,
		Note:        note,
		AllowLocked: true,
	})
}

func (s *Service) Hold(ctx context.Context, tx pgx.Tx, userID, betID, requestID uuid.UUID, stake int64) (store.LedgerEntry, bool, error) {
	return s.Store.ApplyLedger(ctx, tx, store.ApplyLedgerParams{
		UserID:      userID,
		Delta:       -stake,
		Type:        "bet_hold",
		RefType:     "bet",
		RefID:       betID,
		RequestID:   requestID,
		AllowLocked: false,
	})
}

func (s *Service) Win(ctx context.Context, tx pgx.Tx, userID, betID, requestID uuid.UUID, payout int64) (store.LedgerEntry, bool, error) {
	return s.Store.ApplyLedger(ctx, tx, store.ApplyLedgerParams{
		UserID:      userID,
		Delta:       payout,
		Type:        "bet_win",
		RefType:     "bet",
		RefID:       betID,
		RequestID:   requestID,
		AllowLocked: true,
	})
}

func (s *Service) Refund(ctx context.Context, tx pgx.Tx, userID, betID, requestID uuid.UUID, stake int64) (store.LedgerEntry, bool, error) {
	return s.Store.ApplyLedger(ctx, tx, store.ApplyLedgerParams{
		UserID:      userID,
		Delta:       stake,
		Type:        "bet_refund",
		RefType:     "bet",
		RefID:       betID,
		RequestID:   requestID,
		AllowLocked: true,
	})
}
