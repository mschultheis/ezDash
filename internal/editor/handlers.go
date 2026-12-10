package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/schema"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
)

// sourceNameRe is the pattern for names of newly created sources. Existing
// hand-written names that do not match stay editable.
var sourceNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Prefix is the URL prefix of the editor API.
const Prefix = "/api/editor/"

// api serves the editor endpoints over one Store.
type api struct {
	st      *Store
	log     *slog.Logger
	build   func(config.SourceConfig) (source.Instant, error) // sources for Test connection
	limiter *rateLimiter                                      // Test connection, per session
}

// NewHandler returns the editor API under Prefix. Unclassified internal
// errors are logged to log (nil: slog.Default()) with the redacted error
// message only, never file content. wrap is applied to every route,
// including the not-found fallback; it must enforce the editor role and
// CSRF protection (auth.Require(auth.RoleEditor, …)).
//
// Every response carries Cache-Control: no-store. Responses with a file
// or a node of a file carry that file's current version.
func NewHandler(st *Store, log *slog.Logger, wrap func(http.Handler) http.Handler) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	a := &api{st: st, log: log, build: defaultBuild(st.r), limiter: newRateLimiter(testRateLimit, testRateWindow)}
	m := http.NewServeMux()
	route := func(pattern string, f http.HandlerFunc) { m.Handle(pattern, wrap(noStore(f))) }

	route("GET /api/editor/schema", a.getSchema)

	route("GET /api/editor/files/{name}", a.getFile)
	route("PUT /api/editor/files/{name}", a.putFile)

	route("POST /api/editor/tiles", a.createTile)
	route("GET /api/editor/tiles/{id}", a.getTile)
	route("PUT /api/editor/tiles/{id}", a.putTile)
	route("DELETE /api/editor/tiles/{id}", a.deleteTile)
	route("POST /api/editor/tiles/{id}/move", a.moveTile)

	route("GET /api/editor/sources", a.listSources)
	route("POST /api/editor/sources", a.createSource)
	route("GET /api/editor/sources/{name}", a.getSource)
	route("PUT /api/editor/sources/{name}", a.putSource)
	route("DELETE /api/editor/sources/{name}", a.deleteSource)

	route("GET /api/editor/discovery", a.getDiscovery)

	route("GET /api/editor/integrations", a.listIntegrations)
	route("POST /api/editor/test", a.testTile)

	route("GET /api/editor/history/{name}", a.listHistory)
	route("GET /api/editor/history/{name}/{id}", a.getHistory)
	route("POST /api/editor/history/{name}/{id}/restore", a.restore)

	route(Prefix, func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	return m
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		code, b = http.StatusInternalServerError, []byte(`{"error":"internal error"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// safeMsg strips quoted values (which YAML errors echo) and URL userinfo
// from an error message.
func safeMsg(err error) string {
	return secrets.Redact(quoted.ReplaceAllString(err.Error(), "…"))
}

// fail answers err. opErr marks errors of the pure document operations:
// unclassified ones are problems of the document (422), other unclassified
// errors are internal (500, no detail; logged with the redacted message).
func (a *api) fail(w http.ResponseWriter, r *http.Request, err error, opErr bool) {
	var ce *ConflictError
	var ve *ValidationError
	switch {
	case errors.As(err, &ce):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "conflict", "content": string(ce.Current), "version": ce.Version})
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, ve.Msg)
	case errors.Is(err, ErrUnsafeEdit):
		writeError(w, http.StatusUnprocessableEntity, safeMsg(err))
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, ErrPosition):
		writeError(w, http.StatusBadRequest, safeMsg(err))
	case errors.Is(err, ErrExists):
		writeError(w, http.StatusConflict, "source exists")
	case opErr:
		writeError(w, http.StatusUnprocessableEntity, safeMsg(err))
	default:
		a.log.Error("editor: internal error", "method", r.Method, "path", r.URL.Path, "error", safeMsg(err))
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

// decode reads the JSON body into v: unknown fields, trailing data and
// oversized bodies are refused.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, auth.MaxBodyBytes))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		if dec.Decode(&struct{}{}) != io.EOF {
			err = errors.New("trailing data")
		}
	}
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid request body")
		}
		return false
	}
	return true
}

// errVersionRequired is the answer (400) to a change without a version.
const errVersionRequired = "version required"

// load reads name and checks that version is its current version (else
// 409 with the current content; 400 if version is empty). ok false: the
// response is written.
func (a *api) load(w http.ResponseWriter, r *http.Request, name, version string) (cur []byte, curV string, ok bool) {
	if version == "" {
		writeError(w, http.StatusBadRequest, errVersionRequired)
		return nil, "", false
	}
	cur, curV, err := a.st.Read(name)
	if err != nil {
		a.fail(w, r, err, false)
		return nil, "", false
	}
	if version != curV {
		a.fail(w, r, &ConflictError{Current: cur, Version: curV}, false)
		return nil, "", false
	}
	return cur, curV, true
}

// save writes out over cur (version curV) and answers {version} with code.
// Unchanged content is not written.
func (a *api) save(w http.ResponseWriter, r *http.Request, name string, cur []byte, curV string, out []byte, code int) {
	v := curV
	if !bytes.Equal(cur, out) {
		var err error
		if v, err = a.st.Write(name, curV, out); err != nil {
			a.fail(w, r, err, false)
			return
		}
	}
	writeJSON(w, code, map[string]string{"version": v})
}

// edit runs a document operation on name: version check, op, save.
func (a *api) edit(w http.ResponseWriter, r *http.Request, name, version string, code int, op func([]byte) ([]byte, error)) {
	cur, curV, ok := a.load(w, r, name, version)
	if !ok {
		return
	}
	out, err := op(cur)
	if err != nil {
		a.fail(w, r, err, true)
		return
	}
	a.save(w, r, name, cur, curV, out, code)
}

// ---- schema ----

func (a *api) getSchema(w http.ResponseWriter, _ *http.Request) {
	types := schema.SourceTypes()
	srcs := make(map[string]any, len(types))
	for _, t := range types {
		if s, ok := schema.Source(t); ok {
			srcs[t] = s
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tile": schema.Tile(), "sources": srcs, "sourceTypes": types})
}

// ---- raw files ----

func (a *api) getFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	b, v, err := a.st.Read(name)
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name, "content": string(b), "version": v})
}

func (a *api) putFile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content *string `json:"content"`
		Version string  `json:"version"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Content == nil {
		writeError(w, http.StatusBadRequest, "content missing")
		return
	}
	name := r.PathValue("name")
	cur, curV, ok := a.load(w, r, name, body.Version)
	if !ok {
		return
	}
	a.save(w, r, name, cur, curV, []byte(*body.Content), http.StatusOK)
}

// ---- tiles (dashboard.yaml) ----

const dashboardFile = "dashboard.yaml"

type posJSON struct {
	Page  int `json:"page"`
	Group int `json:"group"`
	Index int `json:"index"`
}

func (a *api) getTile(w http.ResponseWriter, r *http.Request) {
	b, v, err := a.st.Read(dashboardFile)
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	tile, pos, err := GetTile(b, r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err, true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tile": tile, "pos": posJSON{pos.Page, pos.Group, pos.Index}, "version": v})
}

func (a *api) putTile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Tile    map[string]any `json:"tile"`
		Version string         `json:"version"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Tile == nil {
		writeError(w, http.StatusBadRequest, "tile missing")
		return
	}
	id := r.PathValue("id")
	if a.st.discoveredID(id) {
		writeError(w, http.StatusConflict, errDiscoveredTile)
		return
	}
	a.edit(w, r, dashboardFile, body.Version, http.StatusOK, func(doc []byte) ([]byte, error) {
		return PutTile(doc, id, body.Tile)
	})
}

func (a *api) createTile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Pos *posJSON `json:"pos"`
		// At appends to the end of a group by name, creating the group
		// and page if needed (pinning a discovered tile).
		At *struct {
			Page  string `json:"page"`
			Group string `json:"group"`
		} `json:"at"`
		Tile    map[string]any `json:"tile"`
		Version string         `json:"version"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Tile == nil || (body.Pos == nil) == (body.At == nil) {
		writeError(w, http.StatusBadRequest, "tile missing, or not exactly one of pos and at")
		return
	}
	a.edit(w, r, dashboardFile, body.Version, http.StatusCreated, func(doc []byte) ([]byte, error) {
		if body.At != nil {
			return AppendTileNamed(doc, body.At.Page, body.At.Group, body.Tile)
		}
		return InsertTile(doc, Pos{body.Pos.Page, body.Pos.Group, body.Pos.Index}, body.Tile)
	})
}

func (a *api) deleteTile(w http.ResponseWriter, r *http.Request) {
	version, ok := queryVersion(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if a.st.discoveredID(id) {
		writeError(w, http.StatusConflict, errDiscoveredTile)
		return
	}
	a.edit(w, r, dashboardFile, version, http.StatusOK, func(doc []byte) ([]byte, error) {
		return DeleteTile(doc, id)
	})
}

func (a *api) moveTile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Pos     *posJSON `json:"pos"`
		Version string   `json:"version"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Pos == nil {
		writeError(w, http.StatusBadRequest, "pos missing")
		return
	}
	id := r.PathValue("id")
	to := Pos{body.Pos.Page, body.Pos.Group, body.Pos.Index}
	a.edit(w, r, dashboardFile, body.Version, http.StatusOK, func(doc []byte) ([]byte, error) {
		return MoveTile(doc, id, to)
	})
}

// queryVersion returns the required ?version= of a DELETE.
func queryVersion(w http.ResponseWriter, r *http.Request) (string, bool) {
	v := r.URL.Query().Get("version")
	if v == "" {
		writeError(w, http.StatusBadRequest, errVersionRequired)
		return "", false
	}
	return v, true
}

// ---- sources (sources.yaml) ----

const sourcesFile = "sources.yaml"

func (a *api) listSources(w http.ResponseWriter, r *http.Request) {
	b, v, err := a.st.Read(sourcesFile)
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	names, err := ListSources(b)
	if err != nil {
		a.fail(w, r, err, true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"names": names, "version": v})
}

func (a *api) getSource(w http.ResponseWriter, r *http.Request) {
	b, v, err := a.st.Read(sourcesFile)
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	src, err := GetSource(b, r.PathValue("name"))
	if err != nil {
		a.fail(w, r, err, true)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": src, "version": v})
}

func (a *api) putSource(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Source  map[string]any `json:"source"`
		Version string         `json:"version"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Source == nil {
		writeError(w, http.StatusBadRequest, "source missing")
		return
	}
	name := r.PathValue("name")
	a.edit(w, r, sourcesFile, body.Version, http.StatusOK, func(doc []byte) ([]byte, error) {
		if isScript(body.Source) || existingScript(doc, name) {
			return nil, errScriptLocked
		}
		return PutSource(doc, name, body.Source)
	})
}

func (a *api) createSource(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string         `json:"name"`
		Source  map[string]any `json:"source"`
		Version string         `json:"version"`
	}
	if !decode(w, r, &body) {
		return
	}
	if !sourceNameRe.MatchString(body.Name) {
		writeError(w, http.StatusBadRequest, "invalid source name (allowed: a-z, 0-9, _ and -, at most 63 characters)")
		return
	}
	if body.Source == nil {
		writeError(w, http.StatusBadRequest, "source missing")
		return
	}
	a.edit(w, r, sourcesFile, body.Version, http.StatusCreated, func(doc []byte) ([]byte, error) {
		if isScript(body.Source) {
			return nil, errScriptLocked
		}
		return CreateSource(doc, body.Name, body.Source)
	})
}

func (a *api) deleteSource(w http.ResponseWriter, r *http.Request) {
	version, ok := queryVersion(w, r)
	if !ok {
		return
	}
	name := r.PathValue("name")
	a.edit(w, r, sourcesFile, version, http.StatusOK, func(doc []byte) ([]byte, error) {
		if existingScript(doc, name) {
			return nil, errScriptLocked
		}
		return DeleteSource(doc, name)
	})
}

// ---- history ----

type historyJSON struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"time"`
	Version string    `json:"version"`
	Size    int       `json:"size"`
}

func (a *api) listHistory(w http.ResponseWriter, r *http.Request) {
	es, err := a.st.History(r.PathValue("name"))
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	out := make([]historyJSON, 0, len(es))
	for _, e := range es {
		out = append(out, historyJSON{e.ID, e.Time.UTC(), e.Version, e.Size})
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out})
}

// getHistory answers the content of one history entry together with the
// current version of the file (the base for a restore).
func (a *api) getHistory(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	b, err := a.st.HistoryRead(name, r.PathValue("id"))
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	_, v, err := a.st.Read(name)
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"content": string(b), "version": v})
}

func (a *api) restore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Version == "" {
		writeError(w, http.StatusBadRequest, errVersionRequired)
		return
	}
	v, err := a.st.Restore(r.PathValue("name"), r.PathValue("id"), body.Version)
	if err != nil {
		a.fail(w, r, err, false)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"version": v})
}
