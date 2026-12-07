// Package netdesc maps network errors to short generic phrases. The phrases
// never contain hosts, addresses, URLs or query strings, so they are safe to
// show to unauthenticated viewers.
package netdesc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"syscall"
)

// Describe maps err to one of: "timeout", "canceled", "connection refused",
// "connection reset", "dns lookup failed", "tls error" or "unreachable".
// It never returns the raw error text.
func Describe(err error) string {
	var (
		dns     *net.DNSError
		netErr  net.Error
		unknown x509.UnknownAuthorityError
		hostErr x509.HostnameError
		certErr x509.CertificateInvalidError
		recHdr  tls.RecordHeaderError
		alert   tls.AlertError
	)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection reset"
	case errors.As(err, &dns):
		return "dns lookup failed"
	case errors.As(err, &unknown), errors.As(err, &hostErr), errors.As(err, &certErr),
		errors.As(err, &recHdr), errors.As(err, &alert):
		return "tls error"
	}
	return "unreachable"
}
