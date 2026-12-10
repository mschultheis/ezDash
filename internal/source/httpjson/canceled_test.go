package httpjson

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

// m4: a canceled request is not logged as a failure.
func TestCanceledRequestNotLogged(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	c := newClient(t, config.SourceConfig{Name: "h", URL: "http://x.home.example"}, nil)
	_ = c.transportErr(fmt.Errorf("Get \"http://x.home.example\": %w", context.Canceled))
	testutil.Require(t, !strings.Contains(logs.String(), "source request failed"), logs.String())
	_ = c.transportErr(fmt.Errorf("Get \"http://x.home.example\": %w", context.DeadlineExceeded))
	testutil.Require(t, strings.Contains(logs.String(), "source request failed"), logs.String())
}
