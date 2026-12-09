package server

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestIndexCarriesConfiguredLanguage(t *testing.T) {
	static := fstest.MapFS{"index.html": {Data: []byte(`<!doctype html><html lang="en"><body>app</body></html>`)}}

	cfg := testConfig()
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, static)
	_, body := get(t, ts.URL+"/")
	testutil.Require(t, strings.Contains(body, `<html lang="en">`) && !strings.Contains(body, "data-language"), "auto: page unchanged: ", body)

	cfg = testConfig()
	cfg.Settings.Language = "de"
	ts = newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, static)
	_, body = get(t, ts.URL+"/some/spa/path")
	testutil.Require(t, strings.Contains(body, `<html lang="de" data-language="de">`), "de: ", body)
}
