// Package script implements the "script" source: it runs an executable from
// the scripts directory and reads a versioned JSON document from its stdout.
package script

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
)

const (
	defaultTimeout = 10 * time.Second
	maxTimeout     = 60 * time.Second
	maxStdout      = 1 << 20
	maxStderr      = 4 << 10
	maxMessage     = 200 // characters
	maxParallel    = 4
	// waitDelay bounds how long Wait waits for children that keep stdout or
	// stderr open after the script itself has exited.
	waitDelay = 500 * time.Millisecond
	// fixedPath is the only PATH a script sees.
	fixedPath = "/usr/local/bin:/usr/bin:/bin"
)

// running limits the number of scripts running at the same time across all
// script sources.
var running = make(chan struct{}, maxParallel)

var (
	errNotFound = errors.New("script: not found or not executable")
	errOutside  = errors.New("script: outside scripts directory")
	errTimeout  = errors.New("script: timeout")
	errTooLarge = errors.New("script: output too large")
)

// Script runs one configured script.
type Script struct {
	name    string
	dir     string
	command string
	args    []string
	env     []string // expanded KEY=value pairs from the configuration
	secrets []string // expanded secret values to redact
	timeout time.Duration
	shared  *source.Shared[Output]

	logMu   sync.Mutex
	lastLog string
}

var refPattern = regexp.MustCompile(`\$\{[^}]*\}`)

// New builds a Script. Env values are expanded immediately so that bad secret
// references fail early (errors name only the reference). The script file
// itself is checked before every run.
func New(cfg config.SourceConfig, r secrets.Resolver) (*Script, error) {
	s := &Script{
		name: cfg.Name, dir: cfg.Script.Dir, command: cfg.Script.Command,
		args: cfg.Script.Args, timeout: cfg.Timeout,
	}
	if s.timeout <= 0 {
		s.timeout = defaultTimeout
	}
	s.timeout = min(s.timeout, maxTimeout)
	keys := make([]string, 0, len(cfg.Script.Env))
	for k := range cfg.Script.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		raw := cfg.Script.Env[k]
		v, err := r.Expand(raw)
		if err != nil {
			return nil, fmt.Errorf("source %q: env %s: %w", cfg.Name, k, err)
		}
		s.env = append(s.env, k+"="+v)
		for _, ref := range refPattern.FindAllString(raw, -1) {
			if sv, err := r.Expand(ref); err == nil && sv != "" {
				s.secrets = append(s.secrets, sv)
			}
		}
	}
	s.shared = source.NewShared(source.DefaultReuse, time.Now, s.fetch)
	return s, nil
}

func (s *Script) redact(msg string) string { return secrets.Redact(msg, s.secrets...) }

// resolve returns the real path of the script after checking that it lies
// inside the scripts directory and is an executable regular file.
func (s *Script) resolve() (string, error) {
	realDir, err := filepath.EvalSymlinks(s.dir)
	if err != nil {
		return "", errNotFound
	}
	p, err := filepath.EvalSymlinks(filepath.Join(s.dir, s.command))
	if err != nil {
		return "", errNotFound
	}
	rel, err := filepath.Rel(realDir, p)
	if err != nil || !filepath.IsLocal(rel) {
		return "", errOutside
	}
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
		return "", errNotFound
	}
	return p, nil
}

// limitWriter keeps at most max bytes; full records that more was written. With fail set, exceeding the limit
// closes overflow once and makes Write fail (the script then gets EPIPE);
// otherwise the excess is discarded silently.
type limitWriter struct {
	buf      bytes.Buffer
	max      int
	full     bool
	fail     bool
	overflow chan struct{}
	once     sync.Once
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if room := w.max - w.buf.Len(); len(p) > room {
		w.buf.Write(p[:max(room, 0)])
		w.full = true
		if w.fail {
			w.once.Do(func() { close(w.overflow) })
			return 0, errTooLarge
		}
		return len(p), nil
	}
	return w.buf.Write(p)
}

// fetch runs the script once (the key is unused) and parses its output.
func (s *Script) fetch(ctx context.Context, _ string) (Output, error) {
	start := time.Now()
	out, stderr, err := s.run(ctx)
	s.observe(start, err)
	if err != nil {
		s.logFailure(err, stderr)
		return Output{}, err
	}
	s.logOK()
	return out, nil
}

// observe records one script run under the configured source name.
func (s *Script) observe(start time.Time, err error) {
	result := "ok"
	switch {
	case errors.Is(err, errTimeout):
		result = "timeout"
	case err != nil:
		result = "error"
	}
	metrics.ScriptRunDuration.Observe(time.Since(start).Seconds(), s.name)
	metrics.ScriptRuns.Inc(s.name, result)
}

func (s *Script) run(ctx context.Context) (Output, string, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	select {
	case running <- struct{}{}:
		defer func() { <-running }()
	case <-ctx.Done():
		return Output{}, "", errTimeout
	}
	// The path is checked right before the start. The file could still be
	// swapped between this check and exec; doing so requires write access to
	// the scripts directory, which already allows running arbitrary code.
	path, err := s.resolve()
	if err != nil {
		return Output{}, "", err
	}

	home, err := os.MkdirTemp("", "ezdash-script-")
	if err != nil {
		return Output{}, "", errors.New("script: cannot create home directory")
	}
	defer s.removeHome(home)

	stdout := &limitWriter{max: maxStdout, fail: true, overflow: make(chan struct{})}
	stderr := s.stderrWriter()
	cmd := exec.Command(path, s.args...)
	cmd.Dir = s.dir
	// The configured variables come first so the fixed ones always win
	// (the configuration also rejects reserved names).
	cmd.Env = append(append([]string(nil), s.env...),
		"PATH="+fixedPath, "HOME="+home, "LANG=C.UTF-8", "EZDASH_SCRIPT_FORMAT=1")
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = waitDelay
	setProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return Output{}, "", errNotFound
	}
	pid := cmd.Process.Pid
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var timedOut, tooLarge bool
	select {
	case err = <-done:
	case <-ctx.Done():
		timedOut = true
		killGroup(pid)
		err = <-done
	case <-stdout.overflow:
		tooLarge = true
		killGroup(pid)
		err = <-done
	}
	// Kill whatever the script left behind (background children), whether
	// it succeeded or not, so nothing piles up across runs. The group is
	// gone already (ESRCH) if no member is left.
	killGroup(pid)
	select {
	case <-stdout.overflow:
		tooLarge = true
	default:
	}
	errText := s.stderrText(stderr)
	var exitErr *exec.ExitError
	switch {
	case tooLarge:
		return Output{}, errText, errTooLarge
	case timedOut:
		return Output{}, errText, errTimeout
	case errors.Is(err, exec.ErrWaitDelay):
		// The script exited but left children holding its output open;
		// they have been killed above. Use the output read so far.
	case errors.As(err, &exitErr):
		if code := exitErr.ExitCode(); code >= 0 {
			return Output{}, errText, fmt.Errorf("script: exit status %d", code)
		}
		return Output{}, errText, errors.New("script: terminated by signal")
	case err != nil:
		return Output{}, errText, errors.New("script: run failed")
	}

	out, err := ParseOutput(stdout.buf.Bytes())
	if err != nil {
		return Output{}, errText, fmt.Errorf("script: invalid output: %s", s.redact(err.Error()))
	}
	out.Message = truncate(s.redact(out.Message), maxMessage)
	for k, v := range out.Texts {
		out.Texts[k] = s.redact(v)
	}
	return out, errText, nil
}

// stderrWriter captures stderr plus enough extra bytes that a secret starting
// within the first maxStderr bytes is captured completely.
func (s *Script) stderrWriter() *limitWriter {
	longest := 0
	for _, sec := range s.secrets {
		longest = max(longest, len(sec))
	}
	return &limitWriter{max: maxStderr + longest}
}

// stderrText redacts the captured stderr and only then cuts it to maxStderr
// bytes. If the capture was cut, a secret fragment can only remain in its
// last longest-1 bytes (text after the last replacement is unchanged), so
// that many bytes are dropped first.
func (s *Script) stderrText(w *limitWriter) string {
	text := s.redact(w.buf.String())
	if w.full {
		text = text[:max(len(text)-(w.max-maxStderr), 0)]
	}
	if len(text) > maxStderr {
		text = text[:maxStderr]
	}
	return strings.ToValidUTF8(text, "")
}

// removeHome deletes the per-run home directory. A script may leave
// read-only directories behind; they are made writable and removal retried.
func (s *Script) removeHome(home string) {
	if os.RemoveAll(home) == nil {
		return
	}
	_ = filepath.WalkDir(home, func(p string, d fs.DirEntry, err error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	if err := os.RemoveAll(home); err != nil {
		slog.Warn("script home directory not removed", "source", s.name, "err", err)
	}
}

func truncate(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}

// logFailure logs a failed run with its redacted stderr whenever the error
// changes, so a permanently broken script does not flood the log.
func (s *Script) logFailure(err error, stderr string) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	if err.Error() == s.lastLog {
		return
	}
	s.lastLog = err.Error()
	slog.Warn("script failed", "source", s.name, "err", err.Error(), "stderr", strings.TrimSpace(s.redact(stderr)))
}

func (s *Script) logOK() {
	s.logMu.Lock()
	s.lastLog = ""
	s.logMu.Unlock()
}

// Query implements source.Querier. The query is the name of a value or text,
// or "*" for all values and texts (labelled by name, sorted by name).
func (s *Script) Query(ctx context.Context, query string) (source.Result, error) {
	out, err := s.shared.Get(ctx, "")
	if err != nil {
		return source.Result{}, err
	}
	name := strings.TrimSpace(query)
	res := source.Result{Status: out.Status, Message: out.Message}
	var names []string
	if name == "*" {
		for n := range out.Values {
			names = append(names, n)
		}
		for n := range out.Texts {
			names = append(names, n)
		}
		sort.Strings(names)
	} else {
		_, isValue := out.Values[name]
		_, isText := out.Texts[name]
		_, isSeries := out.Series[name]
		if !isValue && !isText && !isSeries {
			return source.Result{}, fmt.Errorf("script output has no value %q", name)
		}
		names = []string{name}
	}
	res.Samples = make([]source.Sample, 0, len(names))
	texts := make([]string, len(names))
	points := make([][]source.Point, len(names))
	anyText, anySeries := false, false
	for i, n := range names {
		smp := source.Sample{}
		if name == "*" {
			smp.Labels = map[string]string{"name": n}
		}
		if v, ok := out.Values[n]; ok {
			smp.Value = &v
		}
		if t, ok := out.Texts[n]; ok {
			texts[i], anyText = t, true
		}
		if p, ok := out.Series[n]; ok {
			points[i], anySeries = p, true
		}
		res.Samples = append(res.Samples, smp)
	}
	if anyText {
		res.Texts = texts
	}
	if anySeries {
		res.Points = points
	}
	return res, nil
}

// Instant implements source.Instant.
func (s *Script) Instant(ctx context.Context, query string) ([]source.Sample, error) {
	res, err := s.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	return res.Samples, nil
}
