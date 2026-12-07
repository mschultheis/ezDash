package auth

import (
	"mime"
	"net/http"
	"net/url"
	"strings"
)

// MaxBodyBytes caps the body of every guarded request.
const MaxBodyBytes = 1 << 20

// GuardError is a rejected state-changing request; Status is the HTTP code.
type GuardError struct {
	Status int
	Msg    string
}

func (e *GuardError) Error() string { return e.Msg }

// safeMethod reports whether m never changes state.
func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead
}

// Guard checks a state-changing request against cross-site use: the Origin
// (if sent) must name r.Host, Sec-Fetch-Site must not be cross-site, the
// body must be JSON and at most MaxBodyBytes. It caps r.Body so a body
// without Content-Length fails while being read. Errors are *GuardError.
func Guard(r *http.Request) error {
	if o := r.Header.Values("Origin"); len(o) > 0 {
		u, err := url.Parse(o[0])
		if len(o) != 1 || err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host) {
			return &GuardError{http.StatusForbidden, "cross-origin request refused"}
		}
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		return &GuardError{http.StatusForbidden, "cross-site request refused"}
	}
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return &GuardError{http.StatusUnsupportedMediaType, "content type must be application/json"}
	}
	if r.ContentLength > MaxBodyBytes {
		return &GuardError{http.StatusRequestEntityTooLarge, "request body too large"}
	}
	if r.Body != nil {
		r.Body = http.MaxBytesReader(nil, r.Body, MaxBodyBytes)
	}
	return nil
}
