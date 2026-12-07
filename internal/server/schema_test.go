package server

import (
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/schema"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestSchemaRoute(t *testing.T) {
	st := fakeStore{cfg: testConfig()}
	plain := New(newFakeEngine(), st, t.TempDir(), testStatic)
	authed := newAuthServer(t, st, loginAuth(false))
	for name, h := range map[string]*Server{"no auth": plain, "auth, anonymous": authed} {
		for _, n := range []string{"ezdash", "sources", "dashboard", "template"} {
			w := serve(h, "GET", "/api/schema/"+n+".schema.json", nil, "")
			testutil.Eq(t, w.Code, 200)
			testutil.Eq(t, w.Header().Get("Content-Type"), "application/schema+json")
			want, _ := schema.FileJSON(n)
			testutil.Eq(t, w.Body.String(), string(want))
		}
		for _, p := range []string{"/api/schema/nope.schema.json", "/api/schema/ezdash", "/api/schema/ezdash.json"} {
			w := serve(h, "GET", p, nil, "")
			testutil.Require(t, w.Code == 404, name, p, w.Code)
			testutil.Require(t, strings.Contains(w.Header().Get("Content-Type"), "json"))
		}
	}
	// Other data routes stay gated.
	testutil.Eq(t, serve(authed, "GET", "/api/dashboard", nil, "").Code, 401)
}
