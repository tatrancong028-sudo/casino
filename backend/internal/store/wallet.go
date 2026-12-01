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
	ID           uuid.UUID  `json:"id"`
	UserID       uuid.UUID  `json:"user_id"`
	Delta        int64      `json:"delta"`
	BalanceAfter int64      `json:"balance_after"`
	Type         string     `json:"type"`
	RefType      string     `json:"ref_type"`
	RefID        uuid.UUID  `json:"ref_id"`
	RequestID    uuid.UUID  `json:"request_id"`
	Note         string     `json:"note"`
	CreatedAt    time.Time  `json:"created_at"`
	RoundID      *uuid.UUID `json:"round_id,omitempty"`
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

type WalletStats struct {
	BalanceSum     int64 `json:"balance_sum"`
	AdminCreditSum int64 `json:"admin_credit_sum"`
	AdminDebitSum  int64 `json:"admin_debit_sum"`
	HeldStakeSum   int64 `json:"held_stake_sum"`
}

func (s *Store) WalletStats(ctx context.Context) (WalletStats, error) {
	var st WalletStats
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(SUM(balance), 0) FROM wallets`).Scan(&st.BalanceSum)
	if err != nil {
		return WalletStats{}, err
	}
	err = s.Pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN type = 'admin_credit' THEN delta ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type = 'admin_debit' THEN -delta ELSE 0 END), 0)
		FROM ledger_entries
		WHERE type IN ('admin_credit', 'admin_debit')
	`).Scan(&st.AdminCreditSum, &st.AdminDebitSum)
	if err != nil {
		return WalletStats{}, err
	}
	err = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(stake), 0) FROM bets WHERE status = 'held'
	`).Scan(&st.HeldStakeSum)
	if err != nil {
		return WalletStats{}, err
	}
	return st, nil
}

func (s *Store) ListLedger(ctx context.Context, userID uuid.UUID, cursor *uuid.UUID, limit int) ([]LedgerEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows pgx.Rows
	var err error
	if cursor == nil {
		rows, err = s.Pool.Query(ctx, `
			SELECT l.id, l.user_id, l.delta, l.balance_after, l.type, l.ref_type, l.ref_id, l.request_id, l.note, l.created_at,
			       b.round_id
			FROM ledger_entries l
			LEFT JOIN bets b ON l.ref_type = 'bet' AND b.id = l.ref_id
			WHERE l.user_id = $1
			ORDER BY l.created_at DESC, l.id DESC
			LIMIT $2
		`, userID, limit)
	} else {
		rows, err = s.Pool.Query(ctx, `
			SELECT l.id, l.user_id, l.delta, l.balance_after, l.type, l.ref_type, l.ref_id, l.request_id, l.note, l.created_at,
			       b.round_id
			FROM ledger_entries l
			LEFT JOIN bets b ON l.ref_type = 'bet' AND b.id = l.ref_id
			WHERE l.user_id = $1
			  AND (l.created_at, l.id) < (
			      SELECT created_at, id FROM ledger_entries WHERE id = $2 AND user_id = $1
			  )
			ORDER BY l.created_at DESC, l.id DESC
			LIMIT $3
		`, userID, *cursor, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LedgerEntry
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.ID, &e.UserID, &e.Delta, &e.BalanceAfter, &e.Type, &e.RefType, &e.RefID, &e.RequestID, &e.Note, &e.CreatedAt, &e.RoundID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
