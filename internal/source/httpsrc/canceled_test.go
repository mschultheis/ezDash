package httpsrc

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

// m4: a canceled request (client gone, config reload) is not a failure
// worth a warning; other transport errors still are.
func TestCanceledRequestNotLogged(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	c, err := New("http", config.SourceConfig{Name: "h", URL: "http://x.home.example"}, resolver(nil))
	testutil.Require(t, err == nil, err)
	_ = c.transportErr(fmt.Errorf("Get \"http://x.home.example\": %w", context.Canceled))
	testutil.Require(t, !strings.Contains(logs.String(), "source request failed"), logs.String())
	_ = c.transportErr(fmt.Errorf("Get \"http://x.home.example\": %w", context.DeadlineExceeded))
	testutil.Require(t, strings.Contains(logs.String(), "source request failed"), logs.String())
}
