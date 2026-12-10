package source

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"

	"github.com/mschultheis/ezdash/internal/netdesc"
)

// Error classes of a failed source query. The ids are stable: they key
// template hints, the UI translations and the ezdash_source_errors_total
// metric.
const (
	ClassUnreachable = "unreachable"
	ClassTLS         = "tls"
	ClassRedirect    = "redirect"
	ClassAuth        = "auth"
	ClassForbidden   = "forbidden"
	ClassLogin       = "login"
	ClassNotFound    = "not_found"
	ClassFormat      = "format"
	ClassNoValue     = "no_value"
	ClassServer      = "server"
)

// Error is a classified source error. Msg is short and free of secrets, hosts
// and query strings; Path is the request path without its query string.
type Error struct {
	Class string
	Msg   string
	Path  string
}

// Error returns the message.
func (e *Error) Error() string { return e.Msg }

// ClassifyStatus classifies a non-2xx HTTP status. path is the request path
// without a query string (may be empty).
func ClassifyStatus(code int, path string) *Error {
	e := &Error{Path: path}
	switch {
	case code >= 300 && code < 400:
		e.Class, e.Msg = ClassRedirect, fmt.Sprintf("HTTP %d: redirected (not followed)", code)
	case code == 401:
		e.Class, e.Msg = ClassAuth, "HTTP 401: token rejected"
	case code == 403:
		e.Class, e.Msg = ClassForbidden, "HTTP 403: token lacks permission"
	case code == 404:
		e.Class, e.Msg = ClassNotFound, "HTTP 404"
		if path != "" {
			e.Msg += " on " + path
		}
	default:
		e.Class, e.Msg = ClassServer, fmt.Sprintf("HTTP %d", code)
	}
	return e
}

// ClassifyTransport classifies a transport-level error (dial, TLS, read).
// The message never contains the host or URL.
func ClassifyTransport(err error) *Error {
	var (
		unknown x509.UnknownAuthorityError
		hostErr x509.HostnameError
		certErr x509.CertificateInvalidError
		recHdr  tls.RecordHeaderError
		alert   tls.AlertError
	)
	switch {
	case errors.As(err, &unknown), errors.As(err, &hostErr), errors.As(err, &certErr):
		return &Error{Class: ClassTLS, Msg: "certificate not trusted"}
	case errors.As(err, &recHdr), errors.As(err, &alert):
		return &Error{Class: ClassTLS, Msg: "TLS handshake failed"}
	}
	return &Error{Class: ClassUnreachable, Msg: netdesc.Describe(err)}
}

// FormatError reports an answer that is not JSON; an HTML page is called out
// because it usually means the URL points to a web UI or a login page.
func FormatError(body []byte) *Error {
	msg := "answer is not JSON"
	if strings.HasPrefix(strings.TrimSpace(string(body[:min(len(body), 512)])), "<") {
		msg += " (looks like an HTML page)"
	}
	return &Error{Class: ClassFormat, Msg: msg}
}

// NoValue reports an expression that selected nothing in the answer.
func NoValue(expr, path string) *Error {
	msg := expr + " matched nothing"
	if path != "" {
		msg += " on " + path
	}
	return &Error{Class: ClassNoValue, Msg: msg, Path: path}
}

// DefaultHints are the English default hints per class, for command-line
// output (ezdash check -probe). The UI has its own translated copy
// (web/messages/<locale>.json, error_hint_<class>); keep them in sync.
var DefaultHints = map[string]string{
	ClassUnreachable: "Check the url param and that ezDash's network can reach it.",
	ClassTLS:         "Use the service's proper certificate, or a sources.yaml source with insecure_tls.",
	ClassRedirect:    "The URL is probably incomplete or uses http instead of https (redirects are never followed).",
	ClassAuth:        "Check the secret; see the integration's token setup.",
	ClassForbidden:   "The token lacks a permission; see the integration's required permissions.",
	ClassLogin:       "Check the credentials (user and password, or the OAuth2 client and token endpoint); the login path may differ in this service version.",
	ClassNotFound:    "The service version may not have this endpoint.",
	ClassFormat:      "The URL points to a web UI or a login page, not the API.",
	ClassNoValue:     "The service may have changed its API, or the object does not exist.",
	ClassServer:      "The service itself reports an error; see its logs.",
}
