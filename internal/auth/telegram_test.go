package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"testing"
	"time"
)

func TestVerifyInitData(t *testing.T) {
	token := "dev-telegram-bot-token"
	now := time.Unix(1_700_000_000, 0)
	user := `{"id":123456,"first_name":"Test","last_name":"User","username":"tester"}`
	initData := signInitData(t, token, user, now.Unix())

	got, err := VerifyInitData(initData, token, now, 24*time.Hour)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got.ID != 123456 || got.DisplayName() != "Test User" {
		t.Fatalf("user = %+v", got)
	}

	if _, err := VerifyInitData(initData, "wrong", now, 24*time.Hour); err == nil {
		t.Fatal("expected invalid hash")
	}
	if _, err := VerifyInitData(initData, token, now.Add(25*time.Hour), 24*time.Hour); err == nil {
		t.Fatal("expected expired")
	}
}

func signInitData(t *testing.T, botToken, userJSON string, authDate int64) string {
	t.Helper()
	vals := url.Values{}
	vals.Set("auth_date", fmt.Sprintf("%d", authDate))
	vals.Set("user", userJSON)
	pairs := []string{
		"auth_date=" + vals.Get("auth_date"),
		"user=" + userJSON,
	}
	check := pairs[0] + "\n" + pairs[1]
	if pairs[1] < pairs[0] {
		check = pairs[1] + "\n" + pairs[0]
	}
	mac := hmac.New(sha256.New, hmacSHA256([]byte("WebAppData"), []byte(botToken)))
	_, _ = mac.Write([]byte(check))
	vals.Set("hash", hex.EncodeToString(mac.Sum(nil)))
	return vals.Encode()
}
