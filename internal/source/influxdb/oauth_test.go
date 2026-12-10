package influxdb

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestOAuthBearerAndRefresh(t *testing.T) {
	var mu sync.Mutex
	issued, valid, queries, rejectAll := 0, map[string]bool{}, 0, false
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.FormValue("client_secret") != "pw-456" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		issued++
		tok := fmt.Sprintf("at-%d", issued)
		valid[tok] = true
		_, _ = fmt.Fprintf(w, `{"access_token":%q,"token_type":"Bearer","expires_in":300}`, tok)
	})
	mux.HandleFunc("/query", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		queries++
		if a := r.Header.Get("Authorization"); rejectAll || len(a) < 7 || !valid[a[7:]] {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"authorization failed"}`))
			return
		}
		_, _ = w.Write([]byte(twoSeries))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := newClient(t, config.SourceConfig{URL: srv.URL, Database: "telegraf", OAuth2: &config.OAuth2{
		TokenURL: srv.URL + "/token", Grant: config.GrantClientCredentials, ClientID: "ezdash",
		ClientSecret: "${EZDASH_SECRET_P}", ClientAuth: config.ClientAuthPost}})
	const q = `SELECT last("v") FROM "cpu"`
	_, err := c.Instant(context.Background(), q)
	testutil.Require(t, err == nil, err)

	// Revoked: one new token, one retry.
	mu.Lock()
	clear(valid)
	mu.Unlock()
	_, err = c.Instant(context.Background(), q)
	testutil.Require(t, err == nil, err)
	mu.Lock()
	testutil.Eq(t, issued, 2)
	testutil.Eq(t, queries, 3)
	mu.Unlock()

	// A token that never works is reported as auth error, without a loop.
	mu.Lock()
	rejectAll = true
	mu.Unlock()
	_, err = c.Instant(context.Background(), q)
	var se *source.Error
	testutil.Require(t, errors.As(err, &se) && se.Class == source.ClassAuth, err)
	_, err = c.Instant(context.Background(), q)
	testutil.Require(t, err != nil, "no error")
	mu.Lock()
	testutil.Eq(t, issued, 3) // backing off: no fourth token
	mu.Unlock()
}
