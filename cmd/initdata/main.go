package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

func main() {
	token := flag.String("token", env("TELEGRAM_BOT_TOKEN", "dev-telegram-bot-token"), "bot token")
	id := flag.Int64("id", 123456, "telegram user id")
	name := flag.String("name", "Test User", "first name")
	flag.Parse()

	user := fmt.Sprintf(`{"id":%d,"first_name":%q}`, *id, *name)
	authDate := fmt.Sprintf("%d", time.Now().Unix())
	fields := map[string]string{
		"auth_date": authDate,
		"user":      user,
	}
	pairs := make([]string, 0, len(fields))
	for k, v := range fields {
		pairs = append(pairs, k+"="+v)
	}
	sort.Strings(pairs)
	check := strings.Join(pairs, "\n")
	secret := hmacSHA256([]byte("WebAppData"), []byte(*token))
	sum := hmacSHA256(secret, []byte(check))
	vals := url.Values{}
	for k, v := range fields {
		vals.Set(k, v)
	}
	vals.Set("hash", hex.EncodeToString(sum))
	fmt.Println(vals.Encode())
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
