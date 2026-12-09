package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mschultheis/ezdash/internal/secrets"
)

const (
	maxRetention  = 90 * 24 * time.Hour
	maxResolution = 24 * time.Hour
	// maxDurationDays keeps "<n>d" far from time.Duration overflow.
	maxDurationDays = 36500
	maxScriptTime   = 60 * time.Second
	maxListValues   = 20
	scriptsDirName  = "scripts"
	defaultHTTPVerb = "GET"
)

func init() { widgets["list"] = true }

var scriptEnvName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// reservedEnv are script env names a config may not set: those ezDash sets
// itself, and those that make an interpreter or the dynamic loader run
// other code (BASH_ENV, LD_PRELOAD, ...). Names with a prefix in
// reservedEnvPrefixes are refused as well.
var reservedEnv = map[string]bool{
	"PATH": true, "HOME": true, "LANG": true, "EZDASH_SCRIPT_FORMAT": true,
	"BASH_ENV": true, "ENV": true, "SHELLOPTS": true, "BASHOPTS": true, "IFS": true, "PS4": true,
	"PYTHONSTARTUP": true, "PYTHONPATH": true, "PYTHONHOME": true, "PYTHONINSPECT": true,
	"PERL5OPT": true, "PERL5LIB": true, "PERLLIB": true,
	"RUBYOPT": true, "RUBYLIB": true, "NODE_OPTIONS": true, "NODE_PATH": true,
	"GCONV_PATH": true,
}

var reservedEnvPrefixes = []string{"LD_", "DYLD_", "BASH_FUNC_"}

func reservedEnvName(k string) bool {
	if reservedEnv[k] {
		return true
	}
	for _, p := range reservedEnvPrefixes {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

// ParseLongDuration parses a Go duration or "<n>d" (whole days). The result
// must be positive.
func ParseLongDuration(s string) (time.Duration, error) {
	if n, ok := strings.CutSuffix(s, "d"); ok {
		days, err := strconv.Atoi(n)
		if err != nil || days <= 0 || days > maxDurationDays {
			return 0, fmt.Errorf("invalid duration %q", s)
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	if d <= 0 {
		return 0, fmt.Errorf("duration must be positive: %q", s)
	}
	return d, nil
}

func longDur(s string, def time.Duration) (time.Duration, error) {
	if s == "" {
		return def, nil
	}
	return ParseLongDuration(s)
}

func loadHistory(r rawHistory, s *Settings) error {
	h := History{Disabled: r.Enabled != nil && !*r.Enabled}
	var err error
	for _, f := range []struct {
		name string
		in   string
		def  time.Duration
		out  *time.Duration
	}{
		{"retention", r.Retention, 7 * 24 * time.Hour, &h.Retention},
		{"raw", r.Raw, 24 * time.Hour, &h.Raw},
		{"resolution", r.Resolution, 5 * time.Minute, &h.Resolution},
	} {
		if *f.out, err = longDur(f.in, f.def); err != nil {
			return fmt.Errorf("ezdash.yaml: history: %s: %w", f.name, err)
		}
	}
	if h.Retention > maxRetention {
		return errors.New("ezdash.yaml: history: retention: at most 90d")
	}
	if h.Raw > h.Retention {
		return errors.New("ezdash.yaml: history: raw must not exceed retention")
	}
	if h.Resolution > maxResolution {
		return errors.New("ezdash.yaml: history: resolution: at most 24h")
	}
	if h.Resolution > h.Raw {
		return errors.New("ezdash.yaml: history: resolution must not exceed raw")
	}
	s.History = h
	return nil
}

// checkSourceM2 validates the M2 fields of source name (whose common fields
// are already in sc) and fills sc.HTTP / sc.Script.
func checkSourceM2(dir, name string, sc *SourceConfig, m rawSourceM2, r secrets.Resolver) error {
	var err error
	switch sc.Type {
	case "prometheus":
		err = m.reject("prometheus", "method", "body", "insecure_tls", "format", "command", "args", "env")
	case "influxdb":
		err = m.reject("influxdb", "method", "body", "insecure_tls", "format", "command", "args", "env")
	case "http":
		if err = m.reject("http", "command", "args", "env"); err == nil {
			err = checkHTTPSource(sc, m, r)
		}
	case "script":
		err = checkScriptSource(dir, sc, m, r)
	}
	if err != nil {
		return fmt.Errorf("sources.yaml: sources.%s: %w", name, err)
	}
	return nil
}

// reject fails for the first of the named fields that is set.
func (m rawSourceM2) reject(typ string, fields ...string) error {
	set := map[string]bool{
		"method": m.Method != "", "format": m.Format != "", "body": m.Body != "", "insecure_tls": m.InsecureTLS,
		"command": m.Command != "", "args": len(m.Args) > 0, "env": len(m.Env) > 0,
	}
	for _, f := range fields {
		if set[f] {
			return fmt.Errorf("%s is not allowed for type %s", f, typ)
		}
	}
	return nil
}

func checkHTTPSource(sc *SourceConfig, m rawSourceM2, r secrets.Resolver) error {
	method := m.Method
	if method == "" {
		method = defaultHTTPVerb
	}
	if method != "GET" && method != "POST" {
		return errors.New("method: must be GET or POST")
	}
	if err := r.Check(m.Body); err != nil {
		return fmt.Errorf("body: %w", err)
	}
	switch m.Format {
	case "", "json", "prometheus":
	default:
		return errors.New("format: must be json or prometheus")
	}
	sc.HTTP = HTTPOptions{Method: method, Body: m.Body, Format: m.Format, InsecureTLS: m.InsecureTLS}
	return nil
}

func checkScriptSource(dir string, sc *SourceConfig, m rawSourceM2, r secrets.Resolver) error {
	if err := m.reject("script", "method", "body", "insecure_tls", "format"); err != nil {
		return err
	}
	if sc.URL != "" {
		return errors.New("url is not allowed for type script")
	}
	if len(sc.Headers) > 0 {
		return errors.New("headers is not allowed for type script")
	}
	if m.Command == "" {
		return errors.New("command is required")
	}
	if !filepath.IsLocal(m.Command) {
		return errors.New("command: must stay inside the scripts directory")
	}
	if sc.Timeout > maxScriptTime {
		return errors.New("timeout: at most 60s")
	}
	for k, v := range m.Env {
		if !scriptEnvName.MatchString(k) {
			return fmt.Errorf("env.%s: invalid variable name", k)
		}
		if reservedEnvName(k) {
			return fmt.Errorf("env.%s: reserved", k)
		}
		if err := r.Check(v); err != nil {
			return fmt.Errorf("env.%s: %w", k, err)
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("config directory: %w", err)
	}
	sc.Script = ScriptOptions{Dir: filepath.Join(abs, scriptsDirName), Command: m.Command, Args: m.Args, Env: m.Env}
	return nil
}

// checkTileM2 validates the M2 widgets.
func checkTileM2(t Tile, r rawTile) error {
	if t.Widget != "list" {
		return nil
	}
	if len(r.Values) == 0 {
		return errors.New("list widget requires values")
	}
	if len(r.Values) > maxListValues {
		return fmt.Errorf("list widget allows at most %d values, got %d", maxListValues, len(r.Values))
	}
	return nil
}
