package game

import (
	crand "crypto/rand"
	"encoding/binary"
	"math/rand"
)

// cryptoSource draws every Int63 from crypto/rand. The engine passes a
// *rand.Rand (as the Module interface requires) but the bits are CSPRNG.
type cryptoSource struct{}

func (cryptoSource) Seed(int64) {}

func (cryptoSource) Int63() int64 {
	var b [8]byte
	if _, err := crand.Read(b[:]); err != nil {
		panic("crypto/rand: " + err.Error())
	}
	return int64(binary.LittleEndian.Uint64(b[:]) & ^uint64(1<<63))
}

func NewCryptoRand() *rand.Rand {
	return rand.New(cryptoSource{})
}
