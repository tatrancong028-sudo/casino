package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type User struct {
	ID             uuid.UUID
	TelegramUserID int64
	DisplayName    string
	Status         string
	CreatedAt      time.Time
}

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.TelegramUserID, &u.DisplayName, &u.Status, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (s *Store) UpsertTelegramUser(ctx context.Context, tgID int64, displayName string) (User, bool, error) {
	id := uuid.New()
	created := false
	var u User
	err := s.WithTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO users (id, telegram_user_id, display_name, status)
			VALUES ($1, $2, $3, 'active')
			ON CONFLICT (telegram_user_id) DO UPDATE
			    SET display_name = EXCLUDED.display_name
			RETURNING id, telegram_user_id, display_name, status, created_at
		`, id, tgID, displayName).Scan(&u.ID, &u.TelegramUserID, &u.DisplayName, &u.Status, &u.CreatedAt)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO wallets (user_id, balance, version)
			VALUES ($1, 0, 1)
			ON CONFLICT (user_id) DO NOTHING
		`, u.ID)
		if err != nil {
			return err
		}
		created = tag.RowsAffected() == 1
		return nil
	})
	return u, created, err
}

func (s *Store) GetUser(ctx context.Context, id uuid.UUID) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `
		SELECT id, telegram_user_id, display_name, status, created_at
		FROM users WHERE id = $1
	`, id))
}

func (s *Store) GetUserByTelegram(ctx context.Context, tgID int64) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `
		SELECT id, telegram_user_id, display_name, status, created_at
		FROM users WHERE telegram_user_id = $1
	`, tgID))
}

func (s *Store) SetUserStatus(ctx context.Context, id uuid.UUID, status string) (User, error) {
	return scanUser(s.Pool.QueryRow(ctx, `
		UPDATE users SET status = $2 WHERE id = $1
		RETURNING id, telegram_user_id, display_name, status, created_at
	`, id, status))
}

type UserWithBalance struct {
	User
	Balance int64
}

type ListUsersParams struct {
	Query  string
	Status string
	Limit  int
	Cursor *uuid.UUID
}

func (s *Store) ListUsers(ctx context.Context, p ListUsersParams) ([]UserWithBalance, error) {
	if p.Limit <= 0 || p.Limit > 100 {
		p.Limit = 50
	}
	q := `
		SELECT u.id, u.telegram_user_id, u.display_name, u.status, u.created_at, COALESCE(w.balance, 0)
		FROM users u
		LEFT JOIN wallets w ON w.user_id = u.id
		WHERE 1=1`
	args := []any{}
	n := 1
	if p.Query != "" {
		q += fmt.Sprintf(` AND (
			u.display_name ILIKE '%%' || $%d || '%%'
			OR CAST(u.telegram_user_id AS TEXT) LIKE '%%' || $%d || '%%'
		)`, n, n)
		args = append(args, p.Query)
		n++
	}
	if p.Status != "" {
		q += fmt.Sprintf(` AND u.status = $%d`, n)
		args = append(args, p.Status)
		n++
	}
	if p.Cursor != nil {
		q += fmt.Sprintf(` AND (u.created_at, u.id) < (
			SELECT created_at, id FROM users WHERE id = $%d
		)`, n)
		args = append(args, *p.Cursor)
		n++
	}
	q += fmt.Sprintf(` ORDER BY u.created_at DESC, u.id DESC LIMIT $%d`, n)
	args = append(args, p.Limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserWithBalance
	for rows.Next() {
		var u UserWithBalance
		if err := rows.Scan(&u.ID, &u.TelegramUserID, &u.DisplayName, &u.Status, &u.CreatedAt, &u.Balance); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
