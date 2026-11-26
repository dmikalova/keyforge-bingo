package server

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// limiter is a token bucket per client IP. Each Cloud Run instance keeps its
// own, which is enough to stop one client filling the database.
type limiter struct {
	every time.Duration
	burst int

	mu      sync.Mutex
	clients map[string]*client
}

type client struct {
	lim  *rate.Limiter
	seen time.Time
}

// maxClients bounds the map. Past it, clients idle longer than a full refill
// are dropped.
const maxClients = 10_000

func newLimiter(every time.Duration, burst int) *limiter {
	return &limiter{every: every, burst: burst, clients: map[string]*client{}}
}

// allow takes n tokens from ip's bucket and reports whether it had them.
func (l *limiter) allow(ip string, n int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.clients) >= maxClients {
		idle := l.every * time.Duration(l.burst)
		for k, c := range l.clients {
			if now.Sub(c.seen) > idle {
				delete(l.clients, k)
			}
		}
	}

	c, ok := l.clients[ip]
	if !ok {
		c = &client{lim: rate.NewLimiter(rate.Every(l.every), l.burst)}
		l.clients[ip] = c
	}

	c.seen = now

	return c.lim.AllowN(now, n)
}

// clientIP is the caller's address. Cloud Run appends the address it saw to
// X-Forwarded-For, so the last entry is the one a client cannot forge.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")

		return strings.TrimSpace(parts[len(parts)-1])
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}
