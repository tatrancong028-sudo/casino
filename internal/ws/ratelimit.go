package ws

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

type limiter struct {
	mu   sync.Mutex
	last map[uuid.UUID]*bucket
}

type bucket struct {
	tokens float64
	t      time.Time
}

func newLimiter() *limiter {
	return &limiter{last: map[uuid.UUID]*bucket{}}
}

func (l *limiter) allow(id uuid.UUID, now time.Time) bool {
	const rate = 20.0
	const burst = 20.0
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.last[id]
	if b == nil {
		l.last[id] = &bucket{tokens: burst - 1, t: now}
		return true
	}
	elapsed := now.Sub(b.t).Seconds()
	b.tokens += elapsed * rate
	if b.tokens > burst {
		b.tokens = burst
	}
	b.t = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
