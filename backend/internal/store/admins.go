package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/tatrancong028-sudo/casino/internal/abac"
	"github.com/tatrancong028-sudo/casino/internal/auth"
)

type Admin struct {
	ID           uuid.UUID
	Username     string
	PasswordHash string
	DisplayName  string
	Status       string
	Attrs        map[string]any
}

func (a Admin) Subject() abac.Subject {
	attrs := a.Attrs
	if attrs == nil {
		attrs = map[string]any{}
	}
	return abac.Subject{
		ID:     a.ID,
		Name:   a.Username,
		Status: a.Status,
		Attrs:  attrs,
	}
}

func scanAdmin(row pgx.Row) (Admin, error) {
	var a Admin
	var raw []byte
	err := row.Scan(&a.ID, &a.Username, &a.PasswordHash, &a.DisplayName, &a.Status, &raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Admin{}, ErrNotFound
		}
		return Admin{}, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a.Attrs); err != nil {
			return Admin{}, err
		}
	}
	return a, nil
}

const adminCols = `id, username, password_hash, display_name, status, attrs`

func (s *Store) GetAdminByUsername(ctx context.Context, username string) (Admin, error) {
	row := s.Pool.QueryRow(ctx, `SELECT `+adminCols+` FROM admins WHERE username = $1`, username)
	return scanAdmin(row)
}

func (s *Store) GetAdmin(ctx context.Context, id uuid.UUID) (Admin, error) {
	row := s.Pool.QueryRow(ctx, `SELECT `+adminCols+` FROM admins WHERE id = $1`, id)
	return scanAdmin(row)
}

func (s *Store) ListAdmins(ctx context.Context) ([]Admin, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+adminCols+` FROM admins ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Admin
	for rows.Next() {
		a, err := scanAdmin(rows)
		if err != nil {
			return nil, err
		}
		a.PasswordHash = ""
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) InsertAdmin(ctx context.Context, a Admin) (Admin, error) {
	raw, err := json.Marshal(a.Attrs)
	if err != nil {
		return Admin{}, err
	}
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	if a.Status == "" {
		a.Status = "active"
	}
	if a.DisplayName == "" {
		a.DisplayName = a.Username
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO admins (id, username, password_hash, display_name, status, attrs)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, a.ID, a.Username, a.PasswordHash, a.DisplayName, a.Status, raw)
	if err != nil {
		if isUnique(err) {
			return Admin{}, ErrConflict
		}
		return a, err
	}
	a.PasswordHash = ""
	return a, nil
}

func (s *Store) EnsureAdminUser(ctx context.Context, username, password, display string, attrs map[string]any) error {
	if username == "" || password == "" {
		return nil
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(attrs)
	if err != nil {
		return err
	}
	if display == "" {
		display = username
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO admins (id, username, password_hash, display_name, status, attrs)
		VALUES ($1, $2, $3, $4, 'active', $5)
		ON CONFLICT (username) DO UPDATE SET
			password_hash = CASE
				WHEN admins.password_hash = '' THEN EXCLUDED.password_hash
				ELSE admins.password_hash
			END,
			attrs = EXCLUDED.attrs
	`, uuid.New(), username, hash, display, raw)
	return err
}

func (s *Store) ListPolicies(ctx context.Context) ([]abac.Policy, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, name, action, effect, when_expr FROM abac_policies ORDER BY name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []abac.Policy
	for rows.Next() {
		var p abac.Policy
		var raw []byte
		if err := rows.Scan(&p.ID, &p.Name, &p.Action, &p.Effect, &raw); err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &p.When); err != nil {
				return nil, err
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SeedPolicies(ctx context.Context, policies []abac.Policy) error {
	var n int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM abac_policies`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	for _, p := range policies {
		raw, err := json.Marshal(p.When)
		if err != nil {
			return err
		}
		if _, err := s.Pool.Exec(ctx, `
			INSERT INTO abac_policies (id, name, action, effect, when_expr)
			VALUES ($1, $2, $3, $4, $5)
		`, p.ID, p.Name, p.Action, p.Effect, raw); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) InsertAdminAudit(ctx context.Context, adminID uuid.UUID, action, effect, policyName, reason string, resource abac.Resource) {
	raw, _ := json.Marshal(resource)
	_, _ = s.Pool.Exec(ctx, `
		INSERT INTO admin_audit_log (id, admin_id, action, effect, policy_name, resource, reason)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, uuid.New(), adminID, action, effect, policyName, raw, reason)
}

func (s *Store) BootstrapABAC(ctx context.Context, bootstrapUser, bootstrapPass, supportUser, supportPass, financeUser, financePass string) error {
	if err := s.SeedPolicies(ctx, abac.DefaultPolicies()); err != nil {
		return err
	}
	if err := s.EnsureAdminUser(ctx, bootstrapUser, bootstrapPass, "Bootstrap", abac.FullAttrs()); err != nil {
		return err
	}
	if err := s.EnsureAdminUser(ctx, supportUser, supportPass, "Support", abac.SupportAttrs()); err != nil {
		return err
	}
	return s.EnsureAdminUser(ctx, financeUser, financePass, "Finance", abac.FinanceAttrs(10_000_000))
}
