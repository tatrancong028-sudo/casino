package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Wallet struct {
	UserID  uuid.UUID
	Balance int64
	Version int64
}

type LedgerEntry struct {
	ID           uuid.UUID `json:"id"`
	UserID       uuid.UUID `json:"user_id"`
	Delta        int64     `json:"delta"`
	BalanceAfter int64     `json:"balance_after"`
	Type         string    `json:"type"`
	RefType      string    `json:"ref_type"`
	RefID        uuid.UUID `json:"ref_id"`
	RequestID    uuid.UUID `json:"request_id"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

type ApplyLedgerParams struct {
	UserID      uuid.UUID
	Delta       int64
	Type        string
	RefType     string
	RefID       uuid.UUID
	RequestID   uuid.UUID
	Note        string
	AllowLocked bool
}

func (s *Store) GetWallet(ctx context.Context, userID uuid.UUID) (Wallet, error) {
	return s.GetWalletTx(ctx, nil, userID)
}

func (s *Store) GetWalletTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (Wallet, error) {
	q := querierFrom(s, tx)
	var w Wallet
	err := q.QueryRow(ctx, `
		SELECT user_id, balance, version FROM wallets WHERE user_id = $1
	`, userID).Scan(&w.UserID, &w.Balance, &w.Version)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Wallet{}, ErrNotFound
		}
		return Wallet{}, err
	}
	return w, nil
}

func scanLedger(row pgx.Row) (LedgerEntry, error) {
	var e LedgerEntry
	err := row.Scan(&e.ID, &e.UserID, &e.Delta, &e.BalanceAfter, &e.Type, &e.RefType, &e.RefID, &e.RequestID, &e.Note, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return LedgerEntry{}, ErrNotFound
	}
	return e, err
}

func applyLedgerTx(ctx context.Context, tx pgx.Tx, p ApplyLedgerParams) (LedgerEntry, bool, error) {
	existing, err := scanLedger(tx.QueryRow(ctx, `
		SELECT id, user_id, delta, balance_after, type, ref_type, ref_id, request_id, note, created_at
		FROM ledger_entries WHERE request_id = $1
	`, p.RequestID))
	if err == nil {
		return existing, true, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return LedgerEntry{}, false, err
	}

	var status string
	var bal int64
	err = tx.QueryRow(ctx, `
		SELECT u.status, w.balance
		FROM wallets w
		JOIN users u ON u.id = w.user_id
		WHERE w.user_id = $1
		FOR UPDATE OF w
	`, p.UserID).Scan(&status, &bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return LedgerEntry{}, false, ErrNotFound
	}
	if err != nil {
		return LedgerEntry{}, false, err
	}
	if status == "locked" && !p.AllowLocked && p.Delta < 0 {
		return LedgerEntry{}, false, ErrUserLocked
	}
	next := bal + p.Delta
	if next < 0 {
		return LedgerEntry{}, false, ErrInsufficient
	}

	e := LedgerEntry{
		ID:           uuid.New(),
		UserID:       p.UserID,
		Delta:        p.Delta,
		BalanceAfter: next,
		Type:         p.Type,
		RefType:      p.RefType,
		RefID:        p.RefID,
		RequestID:    p.RequestID,
		Note:         p.Note,
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO ledger_entries (id, user_id, delta, balance_after, type, ref_type, ref_id, request_id, note)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING created_at
	`, e.ID, e.UserID, e.Delta, e.BalanceAfter, e.Type, e.RefType, e.RefID, e.RequestID, e.Note).Scan(&e.CreatedAt)
	if err != nil {
		if isUnique(err) {
			dup, err2 := scanLedger(tx.QueryRow(ctx, `
				SELECT id, user_id, delta, balance_after, type, ref_type, ref_id, request_id, note, created_at
				FROM ledger_entries WHERE request_id = $1
			`, p.RequestID))
			return dup, true, err2
		}
		return LedgerEntry{}, false, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE wallets SET balance = $2, version = version + 1 WHERE user_id = $1
	`, p.UserID, next)
	if err != nil {
		return LedgerEntry{}, false, err
	}
	return e, false, nil
}

func (s *Store) ApplyLedger(ctx context.Context, tx pgx.Tx, p ApplyLedgerParams) (LedgerEntry, bool, error) {
	if tx != nil {
		return applyLedgerTx(ctx, tx, p)
	}
	var e LedgerEntry
	var dup bool
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		var err error
		e, dup, err = applyLedgerTx(ctx, tx, p)
		return err
	})
	return e, dup, err
}

func (s *Store) ListLedger(ctx context.Context, userID uuid.UUID, cursor *uuid.UUID, limit int) ([]LedgerEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows pgx.Rows
	var err error
	if cursor == nil {
		rows, err = s.Pool.Query(ctx, `
			SELECT id, user_id, delta, balance_after, type, ref_type, ref_id, request_id, note, created_at
			FROM ledger_entries
			WHERE user_id = $1
			ORDER BY created_at DESC, id DESC
			LIMIT $2
		`, userID, limit)
	} else {
		rows, err = s.Pool.Query(ctx, `
			SELECT id, user_id, delta, balance_after, type, ref_type, ref_id, request_id, note, created_at
			FROM ledger_entries
			WHERE user_id = $1
			  AND (created_at, id) < (
			      SELECT created_at, id FROM ledger_entries WHERE id = $2 AND user_id = $1
			  )
			ORDER BY created_at DESC, id DESC
			LIMIT $3
		`, userID, *cursor, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LedgerEntry
	for rows.Next() {
		e, err := scanLedger(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
