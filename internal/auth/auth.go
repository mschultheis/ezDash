// Package auth identifies the caller of a request (trusted proxy header or
// built-in login session cookie) and assigns one of two roles.
//
// Every path fails closed: when the auth settings cannot be loaded, nobody is
// authenticated and anonymous access is denied.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
)

// Role is what a principal may do.
type Role string

const (
	RoleNone   Role = ""
	RoleViewer Role = "viewer"
	RoleEditor Role = "editor"
)

// Principal is the identity behind a request. Method is "proxy", "login",
// "oidc", "kiosk" or "" (anonymous). Nonce is the per-login random value bound into CSRF tokens.
type Principal struct {
	User   string
	Groups []string
	Method string
	Role   Role
	Nonce  string
}

// Service evaluates the current auth settings for each request.
type Service struct {
	settings func() (*config.AuthConfig, error)
	res      secrets.Resolver
	key      []byte
	now      func() time.Time
	lim      *limiter
	kiosk    atomic.Pointer[kioskStore] // nil until EnableKiosk

	httpClient *http.Client // OIDC requests; nil means a default client with timeout

	oidcMu     sync.Mutex // guards the discovered OIDC provider
	oidcProv   *oidcProvider
	oidcErr    error
	oidcErrKey string
	oidcErrAt  time.Time

	mu        sync.Mutex // guards the password hash cache
	hashRef   string
	hashVal   string
	hashFetch time.Time
}

// New returns a Service. settings is called on every use so config reloads
// take effect immediately; an error from it means "unknown" and fails closed.
// keyFile holds the 32-byte session key and is created on first start.
func New(settings func() (*config.AuthConfig, error), r secrets.Resolver, keyFile string, now func() time.Time) (*Service, error) {
	if now == nil {
		now = time.Now
	}
	key, err := loadKey(keyFile)
	if err != nil {
		return nil, err
	}
	return &Service{settings: settings, res: r, key: key, now: now, lim: newLimiter(now)}, nil
}

// config returns the current settings, or nil if they are unknown.
func (s *Service) config() *config.AuthConfig {
	cfg, err := s.settings()
	if err != nil || cfg == nil {
		return nil
	}
	return cfg
}

// Configured reports whether a sign-in method is set up. Unknown settings
// count as configured (fail closed).
func (s *Service) Configured() bool {
	cfg := s.config()
	return cfg == nil || cfg.Configured()
}

// Identify returns the principal for r: trusted proxy header first, then the
// session cookie, then the kiosk cookie, else anonymous.
func (s *Service) Identify(r *http.Request) Principal {
	cfg := s.config()
	if cfg == nil {
		return Principal{Role: RoleNone}
	}
	if p, ok := s.identifyProxy(cfg, r); ok {
		return p
	}
	if p, ok := s.identifyCookie(cfg, r); ok {
		return p
	}
	if p, ok := s.identifyKiosk(r); ok {
		return p
	}
	return anonymous(cfg)
}

func anonymous(cfg *config.AuthConfig) Principal {
	if !cfg.Configured() || cfg.PublicView {
		return Principal{Role: RoleViewer}
	}
	return Principal{Role: RoleNone}
}

// NoAuthAcknowledged reports whether sign-in is deliberately disabled
// (auth.mode: none).
func (s *Service) NoAuthAcknowledged() bool {
	cfg := s.config()
	return cfg != nil && cfg.Mode == "none"
}

// CSRFToken returns the CSRF token for an authenticated principal, or "" for
// anonymous ones.
func (s *Service) CSRFToken(p Principal) string {
	if p.User == "" || p.Method == "" {
		return ""
	}
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("csrf\x00" + p.Method + "\x00" + p.User + "\x00" + p.Nonce))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// CheckCSRF reports whether r carries the X-CSRF-Token header for p.
func (s *Service) CheckCSRF(r *http.Request, p Principal) bool {
	want := s.CSRFToken(p)
	got := r.Header.Get("X-CSRF-Token")
	if want == "" || got == "" {
		return false
	}
	return hmac.Equal([]byte(got), []byte(want))
}
