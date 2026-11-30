package store

import (
	"context"
	"errors"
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
