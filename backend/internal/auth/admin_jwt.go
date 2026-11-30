package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const AdminTokenType = "admin"
const AdminCookieName = "admin_session"

type AdminClaims struct {
	AdminID  uuid.UUID `json:"admin_id"`
	Username string    `json:"username"`
	Typ      string    `json:"typ"`
	jwt.RegisteredClaims
}

func SignAdmin(secret string, adminID uuid.UUID, username string, now time.Time) (string, error) {
	claims := AdminClaims{
		AdminID:  adminID,
		Username: username,
		Typ:      AdminTokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   adminID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenTTL)),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString([]byte(secret))
}

func ParseAdmin(secret, token string) (*AdminClaims, error) {
	parsed, err := jwt.ParseWithClaims(token, &AdminClaims{}, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("%w: unexpected alg", ErrTokenInvalid)
		}
		return []byte(secret), nil
	})
	if err != nil || !parsed.Valid {
		return nil, ErrTokenInvalid
	}
	claims, ok := parsed.Claims.(*AdminClaims)
	if !ok || claims.AdminID == uuid.Nil || claims.Typ != AdminTokenType {
		return nil, ErrTokenInvalid
	}
	return claims, nil
}
