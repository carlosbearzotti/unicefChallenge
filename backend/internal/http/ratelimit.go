package http

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// rateLimiter é um contador de janela fixa por chave (IP). Protege login,
// registro e nonce de força bruta sem estado externo (in-memory, mono-instância).
type rateLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]int
	until  map[string]time.Time
	last   time.Time
}

func newRateLimiter(max int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		max:    max,
		window: window,
		hits:   map[string]int{},
		until:  map[string]time.Time{},
	}
}

// allow devolve true se a requisição da chave pode prosseguir.
func (rl *rateLimiter) allow(key string) bool {
	now := time.Now()
	rl.mu.Lock()
	defer rl.mu.Unlock()

	if rl.max <= 0 {
		return true
	}

	// Limpeza periódica do mapa (janela inteira vencida) para não crescer sem limite.
	if now.Sub(rl.last) >= rl.window {
		rl.hits = map[string]int{}
		rl.until = map[string]time.Time{}
		rl.last = now
	}
	if until, ok := rl.until[key]; ok && now.Before(until) {
		return false
	}
	rl.hits[key]++
	if rl.hits[key] > rl.max {
		rl.until[key] = now.Add(rl.window)
		return false
	}
	return true
}

// clientIP extrai o IP do remetente (RemoteAddr) ignorando porta.
func clientIP(r *http.Request) string {
	addr := r.RemoteAddr
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		addr = addr[:i]
	}
	return addr
}

// rateLimit aplica os limites por IP: mais rígido em /api/auth/* (força bruta),
// padrão nas demais rotas. /health fica isento para healthchecks.
func (s *Server) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		key := clientIP(r)
		lim := s.apiLimiter
		if strings.HasPrefix(r.URL.Path, "/api/auth/") {
			lim = s.authLimiter
		}
		if !lim.allow(key) {
			writeErr(w, http.StatusTooManyRequests, "muitas requisicoes, tente novamente em instantes")
			return
		}
		next.ServeHTTP(w, r)
	})
}
