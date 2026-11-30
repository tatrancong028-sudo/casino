package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInitDataInvalid = errors.New("invalid telegram initData")
	ErrInitDataExpired = errors.New("telegram initData expired")
)

// TelegramUser is the Mini App user object after HMAC verification.
type TelegramUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

func (u TelegramUser) DisplayName() string {
	name := strings.TrimSpace(strings.TrimSpace(u.FirstName) + " " + strings.TrimSpace(u.LastName))
	if name != "" {
		return name
	}
	if u.Username != "" {
		return u.Username
	}
	return fmt.Sprintf("tg:%d", u.ID)
}

// VerifyInitData checks Mini App initData per Telegram WebApp HMAC-SHA256.
// Only the verified payload is trusted; the client-supplied user object is ignored
// until this returns.
func VerifyInitData(initData, botToken string, now time.Time, maxAge time.Duration) (*TelegramUser, error) {
	if strings.TrimSpace(initData) == "" || botToken == "" {
		return nil, ErrInitDataInvalid
	}
	values, err := url.ParseQuery(initData)
	if err != nil {
		return nil, ErrInitDataInvalid
	}
	hash := values.Get("hash")
	if hash == "" {
		return nil, ErrInitDataInvalid
	}

	pairs := make([]string, 0, len(values))
	for k, vs := range values {
		if k == "hash" || len(vs) == 0 {
			continue
		}
		pairs = append(pairs, k+"="+vs[0])
	}
	sort.Strings(pairs)
	check := strings.Join(pairs, "\n")

	secret := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	sum := hmacSHA256(secret, []byte(check))
	got, err := hex.DecodeString(hash)
	if err != nil || !hmac.Equal(got, sum) {
		return nil, ErrInitDataInvalid
	}

	authDateRaw := values.Get("auth_date")
	authUnix, err := strconv.ParseInt(authDateRaw, 10, 64)
	if err != nil {
		return nil, ErrInitDataInvalid
	}
	authAt := time.Unix(authUnix, 0)
	if now.Add(60 * time.Second).Before(authAt) {
		return nil, ErrInitDataExpired
	}
	if maxAge > 0 && now.Sub(authAt) > maxAge {
		return nil, ErrInitDataExpired
	}

	rawUser := values.Get("user")
	if rawUser == "" {
		return nil, ErrInitDataInvalid
	}
	var user TelegramUser
	if err := json.Unmarshal([]byte(rawUser), &user); err != nil || user.ID == 0 {
		return nil, ErrInitDataInvalid
	}
	return &user, nil
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}
