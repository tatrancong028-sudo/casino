package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Bet struct {
	ID          uuid.UUID `json:"id"`
	RoundID     uuid.UUID `json:"round_id"`
	UserID      uuid.UUID `json:"user_id"`
	ClientBetID uuid.UUID `json:"client_bet_id"`
	Market      string    `json:"market"`
	Stake       int64     `json:"stake"`
	Status      string    `json:"status"`
	Payout      int64     `json:"payout"`
	CreatedAt   time.Time `json:"created_at"`
}

func scanBet(row pgx.Row) (Bet, error) {
	var b Bet
	err := row.Scan(&b.ID, &b.RoundID, &b.UserID, &b.ClientBetID, &b.Market, &b.Stake, &b.Status, &b.Payout, &b.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Bet{}, ErrNotFound
	}
	return b, err
}

func (s *Store) InsertBet(ctx context.Context, tx pgx.Tx, b Bet) (Bet, error) {
	err := tx.QueryRow(ctx, `
		INSERT INTO bets (id, round_id, user_id, client_bet_id, market, stake, status, payout)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING created_at
	`, b.ID, b.RoundID, b.UserID, b.ClientBetID, b.Market, b.Stake, b.Status, b.Payout).Scan(&b.CreatedAt)
	if isUnique(err) {
		return Bet{}, ErrConflict
	}
	return b, err
}

func (s *Store) GetBetByClientID(ctx context.Context, tx pgx.Tx, userID, clientBetID uuid.UUID) (Bet, error) {
	q := querierFrom(s, tx)
	return scanBet(q.QueryRow(ctx, `
		SELECT id, round_id, user_id, client_bet_id, market, stake, status, payout, created_at
		FROM bets WHERE user_id = $1 AND client_bet_id = $2
	`, userID, clientBetID))
}

func (s *Store) ListBetsForRound(ctx context.Context, tx pgx.Tx, roundID uuid.UUID) ([]Bet, error) {
	q := querierFrom(s, tx)
	rows, err := query(ctx, q, `
		SELECT id, round_id, user_id, client_bet_id, market, stake, status, payout, created_at
		FROM bets WHERE round_id = $1
		ORDER BY created_at
	`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Bet
	for rows.Next() {
		b, err := scanBet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) ListBetsForRoundUser(ctx context.Context, roundID, userID uuid.UUID) ([]Bet, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, round_id, user_id, client_bet_id, market, stake, status, payout, created_at
		FROM bets WHERE round_id = $1 AND user_id = $2
		ORDER BY created_at
	`, roundID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Bet
	for rows.Next() {
		b, err := scanBet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) UpdateBetSettle(ctx context.Context, tx pgx.Tx, id uuid.UUID, status string, payout int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE bets SET status = $2, payout = $3
		WHERE id = $1 AND status = 'held'
	`, id, status, payout)
	return err
}

func (s *Store) UpdateBetVoid(ctx context.Context, tx pgx.Tx, id uuid.UUID, payout int64) error {
	tag, err := tx.Exec(ctx, `
		UPDATE bets SET status = 'void', payout = $2
		WHERE id = $1 AND status = 'held'
	`, id, payout)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) MarketPots(ctx context.Context, roundID uuid.UUID) (map[string]int64, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT market, COALESCE(SUM(stake), 0)
		FROM bets WHERE round_id = $1 AND status IN ('held','won','lost','refunded')
		GROUP BY market
	`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var m string
		var v int64
		if err := rows.Scan(&m, &v); err != nil {
			return nil, err
		}
		out[m] = v
	}
	return out, rows.Err()
}

type rowQuery interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func query(ctx context.Context, q dbQ, sql string, args ...any) (pgx.Rows, error) {
	if rq, ok := q.(rowQuery); ok {
		return rq.Query(ctx, sql, args...)
	}
	return nil, ErrNotFound
}
