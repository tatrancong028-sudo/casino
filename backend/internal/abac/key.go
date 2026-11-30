package abac

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

const keyPepper = "casino-admin-key-v1:"

func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(keyPepper + key))
	return hex.EncodeToString(sum[:])
}

func NewAPIKey() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
