package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAdminJWTRoundTrip(t *testing.T) {
	secret := "dev-jwt-secret-change-me"
	id := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	tok, err := SignAdmin(secret, id, "bootstrap", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseAdmin(secret, tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.AdminID != id || c.Username != "bootstrap" || c.Typ != AdminTokenType {
		t.Fatalf("%+v", c)
	}
}

func TestPlayerJWTRejectedAsAdmin(t *testing.T) {
	secret := "dev-jwt-secret-change-me"
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	tok, err := Sign(secret, id, 99, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAdmin(secret, tok); err == nil {
		t.Fatal("player token must not parse as admin")
	}
}

func TestPasswordHashCheck(t *testing.T) {
	h, err := HashPassword("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckPassword(h, "correct-horse"); err != nil {
		t.Fatal(err)
	}
	if err := CheckPassword(h, "wrong-password"); err == nil {
		t.Fatal("expected mismatch")
	}
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected short password error")
	}
}
