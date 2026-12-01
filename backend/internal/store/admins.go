package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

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
	for _, p := range policies {
		raw, err := json.Marshal(p.When)
		if err != nil {
			return err
		}
		if _, err := s.Pool.Exec(ctx, `
			INSERT INTO abac_policies (id, name, action, effect, when_expr)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (id) DO NOTHING
		`, p.ID, p.Name, p.Action, p.Effect, raw); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) UpdateAdminStatus(ctx context.Context, id uuid.UUID, status string) (Admin, error) {
	row := s.Pool.QueryRow(ctx, `
		UPDATE admins SET status = $2 WHERE id = $1
		RETURNING `+adminCols+`
	`, id, status)
	a, err := scanAdmin(row)
	if err != nil {
		return Admin{}, err
	}
	a.PasswordHash = ""
	return a, nil
}

func (s *Store) UpdateAdminAttrs(ctx context.Context, id uuid.UUID, attrs map[string]any) (Admin, error) {
	raw, err := json.Marshal(attrs)
	if err != nil {
		return Admin{}, err
	}
	row := s.Pool.QueryRow(ctx, `
		UPDATE admins SET attrs = $2 WHERE id = $1
		RETURNING `+adminCols+`
	`, id, raw)
	a, err := scanAdmin(row)
	if err != nil {
		return Admin{}, err
	}
	a.PasswordHash = ""
	return a, nil
}

func (s *Store) UpdateAdminPassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE admins SET password_hash = $2 WHERE id = $1
	`, id, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type AdminAuditEntry struct {
	ID         uuid.UUID      `json:"id"`
	AdminID    uuid.UUID      `json:"admin_id"`
	Username   string         `json:"username"`
	Action     string         `json:"action"`
	Effect     string         `json:"effect"`
	PolicyName string         `json:"policy_name"`
	Resource   map[string]any `json:"resource"`
	Reason     string         `json:"reason"`
	CreatedAt  time.Time      `json:"created_at"`
}

type ListAdminAuditParams struct {
	AdminID *uuid.UUID
	Action  string
	Since   *time.Time
	Until   *time.Time
	Limit   int
	Cursor  *uuid.UUID
}

func (s *Store) ListAdminAudit(ctx context.Context, p ListAdminAuditParams) ([]AdminAuditEntry, error) {
	if p.Limit <= 0 || p.Limit > 100 {
		p.Limit = 50
	}
	q := `
		SELECT a.id, a.admin_id, COALESCE(adm.username, ''), a.action, a.effect, a.policy_name, a.resource, a.reason, a.created_at
		FROM admin_audit_log a
		LEFT JOIN admins adm ON adm.id = a.admin_id
		WHERE 1=1`
	args := []any{}
	n := 1
	if p.AdminID != nil {
		q += fmt.Sprintf(` AND a.admin_id = $%d`, n)
		args = append(args, *p.AdminID)
		n++
	}
	if p.Action != "" {
		q += fmt.Sprintf(` AND a.action = $%d`, n)
		args = append(args, p.Action)
		n++
	}
	if p.Since != nil {
		q += fmt.Sprintf(` AND a.created_at >= $%d`, n)
		args = append(args, *p.Since)
		n++
	}
	if p.Until != nil {
		q += fmt.Sprintf(` AND a.created_at <= $%d`, n)
		args = append(args, *p.Until)
		n++
	}
	if p.Cursor != nil {
		q += fmt.Sprintf(` AND (a.created_at, a.id) < (
			SELECT created_at, id FROM admin_audit_log WHERE id = $%d
		)`, n)
		args = append(args, *p.Cursor)
		n++
	}
	q += fmt.Sprintf(` ORDER BY a.created_at DESC, a.id DESC LIMIT $%d`, n)
	args = append(args, p.Limit)

	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminAuditEntry
	for rows.Next() {
		var e AdminAuditEntry
		var raw []byte
		if err := rows.Scan(&e.ID, &e.AdminID, &e.Username, &e.Action, &e.Effect, &e.PolicyName, &raw, &e.Reason, &e.CreatedAt); err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &e.Resource)
		}
		if e.Resource == nil {
			e.Resource = map[string]any{}
		}
		out = append(out, e)
	}
	return out, rows.Err()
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
