package netdesc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"syscall"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestDescribe(t *testing.T) {
	wrap := func(err error) error {
		return &url.Error{Op: "Get", URL: "http://secret.internal:9090/api/v1/query?query=up", Err: err}
	}
	cases := []struct {
		err  error
		want string
	}{
		{wrap(context.DeadlineExceeded), "timeout"},
		{wrap(context.Canceled), "canceled"},
		{wrap(&net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}), "connection refused"},
		{wrap(&net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}), "connection reset"},
		{wrap(&net.DNSError{Err: "no such host", Name: "secret.internal"}), "dns lookup failed"},
		{wrap(errors.New("EOF")), "unreachable"},
		{fmt.Errorf("x: %w", errors.New("something")), "unreachable"},
	}
	for _, c := range cases {
		testutil.Eq(t, Describe(c.err), c.want)
	}
}
