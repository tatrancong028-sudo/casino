package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Round struct {
	ID              uuid.UUID       `json:"id"`
	RoomID          string          `json:"room_id"`
	Game            string          `json:"game"`
	Seq             int64           `json:"seq"`
	Phase           string          `json:"phase"`
	Result          json.RawMessage `json:"result"`
	BettingClosesAt time.Time       `json:"betting_closes_at"`
	CreatedAt       time.Time       `json:"created_at"`
	SettledAt       *time.Time      `json:"settled_at,omitempty"`
}

func scanRound(row pgx.Row) (Round, error) {
	var r Round
	err := row.Scan(&r.ID, &r.RoomID, &r.Game, &r.Seq, &r.Phase, &r.Result, &r.BettingClosesAt, &r.CreatedAt, &r.SettledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Round{}, ErrNotFound
	}
	return r, err
}

func (s *Store) InsertRound(ctx context.Context, tx pgx.Tx, r Round) (Round, error) {
	q := querierFrom(s, tx)
	err := q.QueryRow(ctx, `
		INSERT INTO rounds (id, room_id, game, seq, phase, result, betting_closes_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		RETURNING created_at
	`, r.ID, r.RoomID, r.Game, r.Seq, r.Phase, r.Result, r.BettingClosesAt).Scan(&r.CreatedAt)
	return r, err
}

func (s *Store) NextSeq(ctx context.Context, tx pgx.Tx, roomID string) (int64, error) {
	var seq int64
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(seq), 0) + 1 FROM rounds WHERE room_id = $1
	`, roomID).Scan(&seq)
	return seq, err
}

func (s *Store) GetRound(ctx context.Context, id uuid.UUID) (Round, error) {
	return scanRound(s.Pool.QueryRow(ctx, `
		SELECT id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
		FROM rounds WHERE id = $1
	`, id))
}

func (s *Store) GetRoundTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, forUpdate bool) (Round, error) {
	q := `SELECT id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
		FROM rounds WHERE id = $1`
	if forUpdate {
		q += " FOR UPDATE"
	}
	return scanRound(tx.QueryRow(ctx, q, id))
}

func (s *Store) LatestRound(ctx context.Context, roomID string) (Round, error) {
	return scanRound(s.Pool.QueryRow(ctx, `
		SELECT id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
		FROM rounds WHERE room_id = $1
		ORDER BY seq DESC LIMIT 1
	`, roomID))
}

func (s *Store) ListRounds(ctx context.Context, roomID string, limit int) ([]Round, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
		FROM rounds WHERE room_id = $1 AND phase = 'settled'
		ORDER BY seq DESC
		LIMIT $2
	`, roomID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Round
	for rows.Next() {
		r, err := scanRound(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRoundsAllPhases lists recent rounds for a room in any phase (admin).
func (s *Store) ListRoundsAllPhases(ctx context.Context, roomID string, limit int) ([]Round, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
		FROM rounds WHERE room_id = $1
		ORDER BY seq DESC
		LIMIT $2
	`, roomID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Round
	for rows.Next() {
		r, err := scanRound(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) MarkRoundVoided(ctx context.Context, tx pgx.Tx, id uuid.UUID, result json.RawMessage) (Round, error) {
	return scanRound(tx.QueryRow(ctx, `
		UPDATE rounds SET phase = 'voided', result = $2, settled_at = now()
		WHERE id = $1 AND phase IN ('betting', 'locked')
		RETURNING id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
	`, id, result))
}

func (s *Store) LockRound(ctx context.Context, tx pgx.Tx, id uuid.UUID, result json.RawMessage) (Round, error) {
	return scanRound(tx.QueryRow(ctx, `
		UPDATE rounds SET phase = 'locked', result = $2
		WHERE id = $1 AND phase = 'betting'
		RETURNING id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
	`, id, result))
}

func (s *Store) MarkRoundSettled(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	tag, err := tx.Exec(ctx, `
		UPDATE rounds SET phase = 'settled', settled_at = now()
		WHERE id = $1 AND phase IN ('locked', 'settled')
	`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) LockedUnsettledRounds(ctx context.Context) ([]Round, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
		FROM rounds WHERE phase = 'locked' AND settled_at IS NULL
		ORDER BY created_at
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Round
	for rows.Next() {
		r, err := scanRound(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ExpiredBettingRounds(ctx context.Context) ([]Round, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, room_id, game, seq, phase, result, betting_closes_at, created_at, settled_at
		FROM rounds
		WHERE phase = 'betting' AND betting_closes_at <= now()
		ORDER BY created_at
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Round
	for rows.Next() {
		r, err := scanRound(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type dbQ interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func querierFrom(s *Store, tx pgx.Tx) dbQ {
	if tx != nil {
		return tx
	}
	return s.Pool
}
