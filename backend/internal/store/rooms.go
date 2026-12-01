package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

type Room struct {
	ID     string
	Game   string
	Status string
	Config json.RawMessage
}

func scanRoom(row pgx.Row) (Room, error) {
	var r Room
	err := row.Scan(&r.ID, &r.Game, &r.Status, &r.Config)
	if errors.Is(err, pgx.ErrNoRows) {
		return Room{}, ErrNotFound
	}
	return r, err
}

func (s *Store) ListOpenRooms(ctx context.Context) ([]Room, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, game, status, config FROM rooms WHERE status = 'open' ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Room
	for rows.Next() {
		r, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListRooms(ctx context.Context) ([]Room, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, game, status, config FROM rooms ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Room
	for rows.Next() {
		r, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRoom(ctx context.Context, id string) (Room, error) {
	return scanRoom(s.Pool.QueryRow(ctx, `
		SELECT id, game, status, config FROM rooms WHERE id = $1
	`, id))
}
