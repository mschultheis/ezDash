package auth

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mschultheis/ezdash/internal/metrics"
)

// Kiosk tokens sign in wall displays as viewers. The token ("ezk_" + 43
// base64url characters) leaves the server once, in the response to its
// creation; only its SHA-256 is stored. A valid token is exchanged for the
// kiosk cookie, which carries the token id and an HMAC bound to the session
// key and the stored hash, so revoking the token or replacing the key ends
// the kiosk session. Neither token nor hash is ever logged.

const (
	kioskCookieName  = "ezdash_kiosk"
	kioskTokenPrefix = "ezk_"
	kioskTokenLen    = len(kioskTokenPrefix) + 43 // 32 random bytes, base64url
	kioskMaxTokens   = 50
	kioskCookieAge   = 400 * 24 * time.Hour
	kioskFileVersion = 1
	kioskMaxNameLen  = 64
)

var (
	// ErrTooManyTokens: the store already holds kioskMaxTokens tokens.
	ErrTooManyTokens = errors.New("too many kiosk tokens")
	// ErrNotFound: no kiosk token with that id.
	ErrNotFound = errors.New("kiosk token not found")
	// ErrKioskDisabled: EnableKiosk was not called.
	ErrKioskDisabled = errors.New("kiosk tokens not enabled")
	// ErrInvalidName: the name is not 1–64 printable characters.
	ErrInvalidName = errors.New("name must be 1-64 printable characters")
	// ErrInvalidProfile: the profile does not match ^[a-z0-9-]{1,32}$.
	ErrInvalidProfile = errors.New("invalid kiosk profile name")
)

var (
	kioskProfileRe = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	kioskIDRe      = regexp.MustCompile(`^[0-9a-f]{16}$`)
	kioskHashRe    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// KioskToken describes a kiosk token without its secret or hash.
type KioskToken struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Profile string    `json:"profile"`
	Created time.Time `json:"created"`
}

// kioskEntry is one stored token.
type kioskEntry struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Profile string    `json:"profile"`
	Hash    string    `json:"hash"` // sha256 hex of the token
	Created time.Time `json:"created"`
}

type kioskFile struct {
	Version int          `json:"version"`
	Tokens  []kioskEntry `json:"tokens"`
}

// kioskStore holds the tokens of one store file.
type kioskStore struct {
	file string

	mu      sync.RWMutex
	entries []kioskEntry
	byHash  map[string]kioskEntry
}

func (k *kioskStore) set(entries []kioskEntry) {
	k.entries = entries
	k.byHash = make(map[string]kioskEntry, len(entries))
	for _, e := range entries {
		k.byHash[e.Hash] = e
	}
}

func (k *kioskStore) byID(id string) (kioskEntry, bool) {
	for _, e := range k.entries {
		if e.ID == id {
			return e, true
		}
	}
	return kioskEntry{}, false
}

// EnableKiosk turns on kiosk tokens, stored in file (created on the first
// change, dir 0700, file 0600). A malformed file is moved aside to
// <file>.bad-<unix time> (0600, the path is logged, never the content) and
// the store starts empty, so the next change cannot overwrite it. Leftover
// temp files of an interrupted save are removed. Only an unreadable file is
// an error. Looser permissions of an existing file or its directory are
// tightened to 0600 / 0700.
func (s *Service) EnableKiosk(file string) error {
	k := &kioskStore{file: file}
	k.set(nil)
	removeKioskTemps(filepath.Dir(file))
	b, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("kiosk token store: %w", err)
	default:
		if err := tightenPerm(filepath.Dir(file), 0o700); err != nil {
			return fmt.Errorf("kiosk token store: %w", err)
		}
		if err := tightenPerm(file, 0o600); err != nil {
			return fmt.Errorf("kiosk token store: %w", err)
		}
		entries, ok := parseKioskFile(b)
		if !ok {
			bad := file + ".bad-" + strconv.FormatInt(s.now().Unix(), 10)
			if err := os.Rename(file, bad); err != nil {
				return fmt.Errorf("kiosk token store: %w", err)
			}
			if err := os.Chmod(bad, 0o600); err != nil {
				return fmt.Errorf("kiosk token store: %w", err)
			}
			slog.Error("kiosk token store is malformed, moved aside; starting without kiosk tokens", "file", bad)
		}
		k.set(entries)
	}
	s.kiosk.Store(k)
	return nil
}

// removeKioskTemps deletes temp files that an interrupted save left in dir.
func removeKioskTemps(dir string) {
	tmps, _ := filepath.Glob(filepath.Join(dir, ".kiosk-tokens-*"))
	for _, t := range tmps {
		_ = os.Remove(t)
	}
}

// parseKioskFile decodes and validates a store file.
func parseKioskFile(b []byte) ([]kioskEntry, bool) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var f kioskFile
	if d.Decode(&f) != nil || d.More() || f.Version != kioskFileVersion || len(f.Tokens) > kioskMaxTokens {
		return nil, false
	}
	ids, hashes := map[string]bool{}, map[string]bool{}
	for _, e := range f.Tokens {
		if !kioskIDRe.MatchString(e.ID) || !kioskHashRe.MatchString(e.Hash) || validKioskName(e.Name) != nil ||
			!kioskProfileRe.MatchString(e.Profile) || ids[e.ID] || hashes[e.Hash] {
			return nil, false
		}
		ids[e.ID], hashes[e.Hash] = true, true
	}
	return f.Tokens, true
}

func validKioskName(name string) error {
	if !utf8.ValidString(name) || strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > kioskMaxNameLen {
		return ErrInvalidName
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return ErrInvalidName
		}
	}
	return nil
}

// save writes entries atomically (temp file, fsync, rename).
func (k *kioskStore) save(entries []kioskEntry) error {
	if entries == nil {
		entries = []kioskEntry{}
	}
	b, err := json.Marshal(kioskFile{Version: kioskFileVersion, Tokens: entries})
	if err != nil {
		return err
	}
	dir := filepath.Dir(k.file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("kiosk token store: %w", err)
	}
	if err := tightenPerm(dir, 0o700); err != nil {
		return fmt.Errorf("kiosk token store: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".kiosk-tokens-*") // mode 0600
	if err != nil {
		return fmt.Errorf("kiosk token store: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return fmt.Errorf("kiosk token store: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("kiosk token store: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("kiosk token store: %w", err)
	}
	if err := os.Rename(tmp.Name(), k.file); err != nil {
		return fmt.Errorf("kiosk token store: %w", err)
	}
	if d, err := os.Open(dir); err == nil { // persist the rename; best effort
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// KioskTokens lists the kiosk tokens (never nil).
func (s *Service) KioskTokens() []KioskToken {
	out := []KioskToken{}
	k := s.kiosk.Load()
	if k == nil {
		return out
	}
	k.mu.RLock()
	defer k.mu.RUnlock()
	for _, e := range k.entries {
		out = append(out, KioskToken{ID: e.ID, Name: e.Name, Profile: e.Profile, Created: e.Created})
	}
	return out
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	return b, err
}

func kioskHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateKioskToken adds a token for the kiosk profile and returns it with
// its secret, which is not kept and cannot be shown again.
func (s *Service) CreateKioskToken(name, profile string) (KioskToken, string, error) {
	k := s.kiosk.Load()
	if k == nil {
		return KioskToken{}, "", ErrKioskDisabled
	}
	if err := validKioskName(name); err != nil {
		return KioskToken{}, "", err
	}
	if !kioskProfileRe.MatchString(profile) {
		return KioskToken{}, "", ErrInvalidProfile
	}
	secret, err := randomBytes(32)
	if err != nil {
		return KioskToken{}, "", err
	}
	token := kioskTokenPrefix + base64.RawURLEncoding.EncodeToString(secret)

	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.entries) >= kioskMaxTokens {
		return KioskToken{}, "", ErrTooManyTokens
	}
	var id string
	for {
		b, err := randomBytes(8)
		if err != nil {
			return KioskToken{}, "", err
		}
		id = hex.EncodeToString(b)
		if _, taken := k.byID(id); !taken {
			break
		}
	}
	e := kioskEntry{ID: id, Name: name, Profile: profile, Hash: kioskHash(token), Created: s.now().UTC().Truncate(time.Second)}
	entries := append(append([]kioskEntry(nil), k.entries...), e)
	if err := k.save(entries); err != nil {
		return KioskToken{}, "", err
	}
	k.set(entries)
	return KioskToken{ID: e.ID, Name: e.Name, Profile: e.Profile, Created: e.Created}, token, nil
}

// RevokeKioskToken deletes the token with id; its kiosk cookies stop
// working at once.
func (s *Service) RevokeKioskToken(id string) error {
	k := s.kiosk.Load()
	if k == nil {
		return ErrKioskDisabled
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	entries := make([]kioskEntry, 0, len(k.entries))
	for _, e := range k.entries {
		if e.ID != id {
			entries = append(entries, e)
		}
	}
	if len(entries) == len(k.entries) {
		return ErrNotFound
	}
	if err := k.save(entries); err != nil {
		return err
	}
	k.set(entries)
	return nil
}

// kioskMAC binds the cookie to the session key, the token id and its hash.
func (s *Service) kioskMAC(id, hash string) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("kiosk\x00" + id + "\x00" + hash))
	return m.Sum(nil)
}

// kioskLogin checks token and, if it is valid, sets the kiosk cookie. It
// does not rate limit: its only caller, KioskSessionHandler, does.
func (s *Service) kioskLogin(w http.ResponseWriter, r *http.Request, token string) bool {
	k := s.kiosk.Load()
	if k == nil || s.config() == nil || len(token) != kioskTokenLen || !strings.HasPrefix(token, kioskTokenPrefix) {
		return false
	}
	h := kioskHash(token)
	k.mu.RLock()
	e, ok := k.byHash[h]
	k.mu.RUnlock()
	if !ok || subtle.ConstantTimeCompare([]byte(e.Hash), []byte(h)) != 1 {
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name:     kioskCookieName,
		Value:    e.ID + "." + base64.RawURLEncoding.EncodeToString(s.kioskMAC(e.ID, e.Hash)),
		Path:     "/",
		MaxAge:   int(kioskCookieAge / time.Second),
		Expires:  s.now().Add(kioskCookieAge),
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
	return true
}

// identifyKiosk returns the kiosk principal of a valid kiosk cookie. A
// kiosk is always a viewer, whatever auth.editors says.
func (s *Service) identifyKiosk(r *http.Request) (Principal, bool) {
	k := s.kiosk.Load()
	if k == nil {
		return Principal{}, false
	}
	c, err := r.Cookie(kioskCookieName)
	if err != nil || len(c.Value) > maxCookieLen {
		return Principal{}, false
	}
	id, macText, ok := strings.Cut(c.Value, ".")
	if !ok || !kioskIDRe.MatchString(id) {
		return Principal{}, false
	}
	mac, err := base64.RawURLEncoding.DecodeString(macText)
	if err != nil || len(mac) != sha256.Size {
		return Principal{}, false
	}
	k.mu.RLock()
	e, found := k.byID(id)
	k.mu.RUnlock()
	if !found || !hmac.Equal(mac, s.kioskMAC(e.ID, e.Hash)) {
		return Principal{}, false
	}
	return Principal{User: "kiosk:" + e.Name, Method: "kiosk", Role: RoleViewer, Nonce: e.ID}, true
}

// ClearKioskCookie deletes the kiosk cookie in the browser.
func (s *Service) ClearKioskCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     kioskCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// KioskSessionHandler serves POST /api/kiosk/session with body {token}: 204
// and the kiosk cookie for a valid token, 401 otherwise (unknown and revoked
// tokens alike), 429 when the login limiter (shared with the password
// login) refuses the client address, 404 without EnableKiosk.
func (s *Service) KioskSessionHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := Guard(r); err != nil {
			writeGuardError(w, err)
			return
		}
		if s.kiosk.Load() == nil {
			writeError(w, http.StatusNotFound, "kiosk tokens not enabled")
			return
		}
		var body struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
				return
			}
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		ip := s.ClientIP(r)
		if ok, retry := s.lim.allow(ip); !ok {
			metrics.LoginFailures.Inc("rate_limited")
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(retry.Seconds())))))
			writeError(w, http.StatusTooManyRequests, "too many login attempts")
			return
		}
		if !s.kioskLogin(w, r, body.Token) {
			metrics.LoginFailures.Inc("kiosk_invalid")
			writeError(w, http.StatusUnauthorized, "invalid token")
			return
		}
		// Not succeed: a viewer token must not reset the failures that
		// password login shares; only this attempt is taken back.
		s.lim.release(ip)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
}
