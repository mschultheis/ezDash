package registry

import (
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/prometheus"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestNew(t *testing.T) {
	r := secrets.Resolver{Env: func(string) (string, bool) { return "", false }, Dir: "/x"}
	s, err := New(config.SourceConfig{Name: "p", Type: "prometheus", URL: "http://h"}, r)
	testutil.Require(t, err == nil, err)
	c, ok := s.(*prometheus.Client)
	testutil.Require(t, ok, s)
	var _ source.Ranger = c
	_, err = New(config.SourceConfig{Name: "n", Type: "nope", URL: "http://h"}, r)
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "nope"), err)
}
