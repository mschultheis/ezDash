package auth

import (
	"crypto/subtle"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

// dummyHash is a cost-12 bcrypt hash of a random, discarded password. It is
// compared against when the user is wrong so that CheckPassword takes the
// same time either way.
const dummyHash = "$2a$12$6k3k8VzdA9Syy6GgTzMpruzOFFVpRGWvRPtDnWLb5Y6Mgrq1wok1a"

// hashCacheTTL bounds how long an expanded password hash is reused, so file
// secrets are not read on every request yet changes apply quickly.
const hashCacheTTL = 5 * time.Second

// HashPassword returns a bcrypt hash (cost 12) of pw.
func HashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// passwordHash expands the configured hash reference. ok is false if it
// cannot be resolved; the error is dropped on purpose (it would only name the
// reference, and callers fail closed).
func (s *Service) passwordHash(ref string) (hash string, ok bool) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hashRef == ref && s.hashVal != "" {
		if age := now.Sub(s.hashFetch); age >= 0 && age <= hashCacheTTL {
			return s.hashVal, true
		}
	}
	v, err := s.res.Expand(ref)
	if err != nil || v == "" {
		s.hashRef, s.hashVal = "", ""
		return "", false
	}
	s.hashRef, s.hashVal, s.hashFetch = ref, v, now
	return v, true
}

// CheckPassword reports whether user/pass match the configured login. It
// always runs one bcrypt comparison, against a dummy hash when the user (or
// the configuration) is wrong, so timing does not reveal the user name.
func (s *Service) CheckPassword(user, pass string) bool {
	hash, valid := dummyHash, false
	if cfg := s.config(); cfg != nil && cfg.Login != nil {
		userOK := subtle.ConstantTimeCompare([]byte(user), []byte(cfg.Login.Username)) == 1
		h, ok := s.passwordHash(cfg.Login.PasswordHash)
		// A hash that is not valid bcrypt would make the comparison return
		// instantly; use the dummy instead so timing never depends on it.
		if _, err := bcrypt.Cost([]byte(h)); ok && err == nil && userOK {
			hash, valid = h, true
		}
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(pass))
	// bcrypt only looks at the first 72 bytes; refuse longer input outright.
	return valid && err == nil && len(pass) <= 72
}
