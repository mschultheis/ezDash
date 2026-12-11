package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
)

const (
	cookieName      = "ezdash_session"
	keySize         = 32
	defaultSession  = 30 * 24 * time.Hour
	maxCookieLen    = 3800 // below the 4096-byte browser limit incl. name and attributes
	maxClockSkewSec = 60
)

// claims is the cookie payload: user, expiry and issue time (Unix seconds),
// the per-login nonce and whether the cookie was issued with Secure. S keeps
// a renewal Secure even when the renewing request carries no HTTPS hint
// (same-origin GETs send no Origin header).
//
// M is the sign-in method: "" for the built-in login, "oidc" for OpenID
// Connect. G holds the OIDC groups; the signature covers them, so they cannot
// be changed in the browser.
type claims struct {
	U   string   `json:"u"`
	M   string   `json:"m,omitempty"`
	G   []string `json:"g,omitempty"`
	Exp int64    `json:"exp"`
	Iat int64    `json:"iat"`
	N   string   `json:"n"`
	S   bool     `json:"s,omitempty"`
}

// loadKey reads the session key, creating it (dir 0700, file 0600) if absent.
// Errors name the path, never the key.
func loadKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := createKey(path); err != nil {
			return nil, fmt.Errorf("session key %s: %w", path, err)
		}
		key, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("session key %s: %w", path, err)
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("session key %s: want %d bytes, got %d", path, keySize, len(key))
	}
	if err := tightenPerm(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("session key directory %s: %w", filepath.Dir(path), err)
	}
	if err := tightenPerm(path, 0o600); err != nil {
		return nil, fmt.Errorf("session key %s: %w", path, err)
	}
	return key, nil
}

// tightenPerm chmods path to mode if it has any group/other permission bits.
func tightenPerm(path string, mode fs.FileMode) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Mode().Perm()&0o077 == 0 {
		return nil
	}
	return os.Chmod(path, mode)
}

// createKey writes a fresh random key via a temp file and a hard link, so a
// crash never leaves a truncated key and a concurrent creator never
// overwrites one that exists.
func createKey(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	key := make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".session.key-*") // created with mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(key); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Link(tmp.Name(), path); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

func sessionLength(l *config.LoginAuth) time.Duration {
	if l.Session > 0 {
		return l.Session
	}
	return defaultSession
}

// sign returns HMAC-SHA256(key, payload ‖ sha256(passwordHash) ‖ username),
// where payload is the base64url-encoded claims as sent in the cookie. Binding
// the hash and username logs everyone out when either changes.
func (s *Service) sign(payload, passwordHash, username string) []byte {
	ph := sha256.Sum256([]byte(passwordHash))
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(payload))
	m.Write(ph[:])
	m.Write([]byte(username))
	return m.Sum(nil)
}

// verifyCookie returns the claims of a valid session cookie: one of the
// configured login account, or one issued by the configured OIDC sign-in.
func (s *Service) verifyCookie(cfg *config.AuthConfig, r *http.Request) (claims, bool) {
	if cfg.Login == nil && cfg.OIDC == nil {
		return claims{}, false
	}
	c, err := r.Cookie(cookieName)
	if err != nil || len(c.Value) > maxCookieLen {
		return claims{}, false
	}
	payload, sigText, ok := strings.Cut(c.Value, ".")
	if !ok {
		return claims{}, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigText)
	if err != nil || len(sig) != sha256.Size {
		return claims{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return claims{}, false
	}
	// The claims are parsed before the signature check only to pick the
	// signing scheme; nothing from them is used unless the signature matches.
	var cl claims
	if json.Unmarshal(raw, &cl) != nil || cl.N == "" {
		return claims{}, false
	}
	var life time.Duration
	switch cl.M {
	case "":
		if cfg.Login == nil {
			return claims{}, false
		}
		hash, ok := s.passwordHash(cfg.Login.PasswordHash)
		if !ok || !hmac.Equal(sig, s.sign(payload, hash, cfg.Login.Username)) || cl.U != cfg.Login.Username {
			return claims{}, false
		}
		life = sessionLength(cfg.Login)
	case methodOIDC:
		if cfg.OIDC == nil || !hmac.Equal(sig, s.signOIDC(payload, cfg.OIDC)) || cl.U == "" {
			return claims{}, false
		}
		life = cfg.OIDC.Session
	default:
		return claims{}, false
	}
	now := s.now().Unix()
	maxAge := int64(life / time.Second)
	// Enforce both the cookie's own expiry and the currently configured
	// lifetime, so shortening the session setting applies to old cookies.
	if now >= cl.Exp || now >= cl.Iat+maxAge || cl.Iat > now+maxClockSkewSec {
		return claims{}, false
	}
	return cl, true
}

func (s *Service) identifyCookie(cfg *config.AuthConfig, r *http.Request) (Principal, bool) {
	cl, ok := s.verifyCookie(cfg, r)
	if !ok {
		return Principal{}, false
	}
	if cl.M == methodOIDC {
		return Principal{User: cl.U, Groups: cl.G, Method: methodOIDC, Role: editorRole(cfg, cl.U, cl.G), Nonce: cl.N}, true
	}
	return Principal{User: cl.U, Method: "login", Role: RoleEditor, Nonce: cl.N}, true
}

// IssueCookie sets a fresh session cookie for user (after a successful
// CheckPassword). Nothing is set if the login settings are unavailable.
func (s *Service) IssueCookie(w http.ResponseWriter, r *http.Request, user string) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return
	}
	s.issue(w, user, base64.RawURLEncoding.EncodeToString(nonce), secureRequest(r))
}

func (s *Service) issue(w http.ResponseWriter, user, nonce string, secure bool) {
	cfg := s.config()
	if cfg == nil || cfg.Login == nil {
		return
	}
	hash, ok := s.passwordHash(cfg.Login.PasswordHash)
	if !ok {
		return
	}
	now := s.now()
	life := sessionLength(cfg.Login)
	raw, err := json.Marshal(claims{U: user, Exp: now.Add(life).Unix(), Iat: now.Unix(), N: nonce, S: secure})
	if err != nil {
		return
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	sig := base64.RawURLEncoding.EncodeToString(s.sign(payload, hash, cfg.Login.Username))
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    payload + "." + sig,
		Path:     "/",
		MaxAge:   int(life / time.Second),
		Expires:  now.Add(life),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearCookie deletes the session cookie in the browser.
func (s *Service) ClearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// MaybeRenew re-issues p's session cookie when less than half its lifetime
// is left. The nonce is kept, so CSRF tokens already handed out stay valid.
func (s *Service) MaybeRenew(w http.ResponseWriter, r *http.Request, p Principal) {
	if p.Method != "login" {
		return
	}
	cfg := s.config()
	if cfg == nil {
		return
	}
	cl, ok := s.verifyCookie(cfg, r)
	if !ok || cl.M != "" || cl.U != p.User || cl.N != p.Nonce {
		return
	}
	left := time.Duration(cl.Exp-s.now().Unix()) * time.Second
	if left < sessionLength(cfg.Login)/2 {
		// Once Secure, always Secure: the flag is in the signed claims.
		s.issue(w, cl.U, cl.N, cl.S || secureRequest(r))
	}
}
