// Package auth implements guest sessions: secure random tokens, stored only
// as SHA-256 hashes, delivered in an HTTP-only cookie.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"territory-conquest/internal/repository"
)

// CookieName is the session cookie.
const CookieName = "tc_session"

// NewToken returns a 256-bit random URL-safe token and its hash.
func NewToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken hashes a session token for storage and lookup.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// TokenFromRequest extracts a session token from the cookie or an
// Authorization: Bearer header (used by non-browser clients and tests).
func TokenFromRequest(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	if c, err := r.Cookie(CookieName); err == nil {
		return c.Value
	}
	return ""
}

// Sessions resolves tokens to players.
type Sessions struct {
	Store  *repository.Store
	TTL    time.Duration
	Secure bool
}

// ErrNoSession means the request carries no valid session.
var ErrNoSession = errors.New("no valid session")

// Authenticate resolves the player for a request.
func (s *Sessions) Authenticate(ctx context.Context, r *http.Request) (repository.Player, error) {
	token := TokenFromRequest(r)
	if token == "" || len(token) > 128 {
		return repository.Player{}, ErrNoSession
	}
	p, err := s.Store.Q().PlayerByTokenHash(ctx, HashToken(token), s.TTL)
	if errors.Is(err, repository.ErrNotFound) {
		return p, ErrNoSession
	}
	return p, err
}

// SetCookie writes the session cookie.
func (s *Sessions) SetCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(s.TTL.Seconds()),
		HttpOnly: true,
		Secure:   s.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

type ctxKey struct{}

// WithPlayer stores the authenticated player in a context.
func WithPlayer(ctx context.Context, p repository.Player) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// PlayerFrom returns the authenticated player from a context.
func PlayerFrom(ctx context.Context) (repository.Player, bool) {
	p, ok := ctx.Value(ctxKey{}).(repository.Player)
	return p, ok
}

// NormalizeName validates and cleans a display name.
func NormalizeName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", errors.New("name is required")
	}
	if utf8.RuneCountInString(name) > 20 {
		return "", errors.New("name must be at most 20 characters")
	}
	for _, r := range name {
		if unicode.IsControl(r) || r == '<' || r == '>' {
			return "", errors.New("name contains invalid characters")
		}
	}
	return name, nil
}
