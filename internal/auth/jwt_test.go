package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJWTRoundTrip(t *testing.T) {
	secret := "dev-jwt-secret-change-me"
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	now := time.Now()
	tok, err := Sign(secret, id, 99, now)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Parse(secret, tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.UserID != id || c.TgID != 99 {
		t.Fatalf("%+v", c)
	}
	if _, err := Parse("other", tok); err == nil {
		t.Fatal("expected invalid")
	}
}
