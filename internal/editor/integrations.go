package editor

import (
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/probe"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/registry"
)

// Test connection limits: testRateLimit runs per testRateWindow and session.
const (
	testRateLimit  = 10
	testRateWindow = time.Minute
	// maxTestSessions bounds the limiter's memory; the stalest are dropped.
	maxTestSessions = 256
)

// ---- integrations catalog ----

func (a *api) listIntegrations(w http.ResponseWriter, _ *http.Request) {
	infos, errs := config.ListTemplates(a.st.dir)
	if infos == nil {
		infos = []config.TemplateInfo{}
	}
	for i := range infos {
		if infos[i].Params == nil {
			infos[i].Params = []config.ParamInfo{}
		}
	}
	msgs := make([]string, 0, len(errs))
	for _, err := range errs {
		msgs = append(msgs, safeMsg(err))
	}
	writeJSON(w, http.StatusOK, map[string]any{"integrations": infos, "errors": msgs})
}

// ---- test connection ----

// testTile loads the posted tile against the current config (template
// expansion and validation as in the loader, nothing is written), runs its
// queries once with fresh sources and answers the steps. Every string in
// the steps is redacted by the sources.
func (a *api) testTile(w http.ResponseWriter, r *http.Request) {
	if ok, retry := a.limiter.allow(sessionKey(r), a.st.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(retry.Seconds())))))
		writeError(w, http.StatusTooManyRequests, "too many tests, try again in a minute")
		return
	}
	var body struct {
		Tile map[string]any `json:"tile"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Tile == nil {
		writeError(w, http.StatusBadRequest, "tile missing")
		return
	}
	cur, err := config.LoadWith(a.st.dir, a.st.r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "current config is invalid: "+safeMsg(err))
		return
	}
	// JSON is YAML: the loader's strict decoder checks the field names.
	data, err := json.Marshal(body.Tile)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid tile")
		return
	}
	c, t, err := config.LoadTile(a.st.dir, cur, a.st.r, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, safeMsg(err))
		return
	}
	tr, err := probe.Tile(r.Context(), c, t.ID, a.build)
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	steps := tr.Snapshot()
	failed := 0
	for _, s := range steps {
		if s.Error != "" {
			failed++
		}
	}
	a.log.Info("editor: test connection", "template", t.Template, "hosts", sourceHosts(c, t),
		"steps", len(steps), "failed", failed)
	if steps == nil {
		steps = []source.TraceStep{}
	}
	resp := map[string]any{"steps": steps}
	if name, _ := body.Tile["template"].(string); name != "" {
		infos, _ := config.ListTemplates(a.st.dir)
		for _, ti := range infos {
			if ti.Name == name && len(ti.Hints) > 0 {
				resp["hints"] = ti.Hints
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// sourceHosts lists the host names of the sources tile t queries, for the
// log. Only the host is taken: never a path, query or userinfo, and a host
// that is a secret reference is not expanded.
func sourceHosts(c *config.Config, t config.Tile) []string {
	var hosts []string
	for _, b := range append(slices.Clone(t.Values), t.Series...) {
		h := "?"
		if u, err := url.Parse(c.Sources[b.Source].URL); err == nil && u.Hostname() != "" && !strings.Contains(u.Host, "${") {
			h = u.Hostname()
		}
		if !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// sessionKey identifies the caller's session for the rate limit: the user
// plus the per-login nonce (proxy users have none: one bucket per user).
func sessionKey(r *http.Request) string {
	p := auth.FromContext(r.Context())
	return p.Method + "\x00" + p.User + "\x00" + p.Nonce
}

// defaultBuild builds sources like the server does.
func defaultBuild(res secrets.Resolver) func(config.SourceConfig) (source.Instant, error) {
	return func(sc config.SourceConfig) (source.Instant, error) { return registry.New(sc, res) }
}

// rateLimiter allows limit events per window and key (sliding window).
type rateLimiter struct {
	limit  int
	window time.Duration

	mu   sync.Mutex
	seen map[string][]time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, seen: map[string][]time.Time{}}
}

// allow records an event for key at now unless the limit is reached; then
// retry is the time until the oldest event leaves the window.
func (l *rateLimiter) allow(key string, now time.Time) (ok bool, retry time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ts := l.seen[key]
	keep := ts[:0]
	for _, t := range ts {
		if now.Sub(t) < l.window {
			keep = append(keep, t)
		}
	}
	if len(keep) >= l.limit {
		l.seen[key] = keep
		return false, keep[0].Add(l.window).Sub(now)
	}
	if _, ok := l.seen[key]; !ok && len(l.seen) >= maxTestSessions {
		l.evictLocked(now)
	}
	l.seen[key] = append(keep, now)
	return true, 0
}

// evictLocked drops keys without recent events, or else the one whose
// last event is oldest.
func (l *rateLimiter) evictLocked(now time.Time) {
	var oldestKey string
	var oldest time.Time
	for k, ts := range l.seen {
		if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= l.window {
			delete(l.seen, k)
			continue
		}
		if last := ts[len(ts)-1]; oldestKey == "" || last.Before(oldest) {
			oldestKey, oldest = k, last
		}
	}
	if len(l.seen) >= maxTestSessions {
		delete(l.seen, oldestKey)
	}
}
