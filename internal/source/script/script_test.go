package script

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

var (
	_ source.Instant = (*Script)(nil)
	_ source.Querier = (*Script)(nil)
)

func scriptsDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs("testdata/scripts")
	testutil.Require(t, err == nil, err)
	return d
}

func resolver(env map[string]string) secrets.Resolver {
	return secrets.Resolver{Env: func(k string) (string, bool) { v, ok := env[k]; return v, ok }, Dir: "/nonexistent"}
}

func newScript(t *testing.T, opts config.ScriptOptions, timeout time.Duration, env map[string]string) *Script {
	t.Helper()
	if opts.Dir == "" {
		opts.Dir = scriptsDir(t)
	}
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	s, err := New(config.SourceConfig{Name: "s", Type: "script", Timeout: timeout, Script: opts}, resolver(env))
	testutil.Require(t, err == nil, err)
	return s
}

func value(t *testing.T, s source.Sample) float64 {
	t.Helper()
	testutil.Require(t, s.Value != nil, "nil value")
	return *s.Value
}

func TestValuesAndStatus(t *testing.T) {
	s := newScript(t, config.ScriptOptions{Command: "ok.sh"}, 0, nil)
	ctx := context.Background()

	res, err := s.Query(ctx, "used")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(res.Samples) == 1, res)
	testutil.Eq(t, value(t, res.Samples[0]), 91.0)
	testutil.Eq(t, res.Status, "warn")
	testutil.Eq(t, res.Message, "disk 91%")
	testutil.Eq(t, len(res.Texts), 0)
	testutil.Eq(t, res.Points == nil, true)

	res, err = s.Query(ctx, "host")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(res.Samples) == 1, res)
	testutil.Eq(t, res.Samples[0].Value == nil, true)
	testutil.Eq(t, res.Texts, []string{"nas"})

	res, err = s.Query(ctx, "*")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(res.Samples) == 2, res)
	testutil.Eq(t, res.Samples[0].Labels, map[string]string{"name": "host"})
	testutil.Eq(t, res.Samples[0].Value == nil, true)
	testutil.Eq(t, res.Samples[1].Labels, map[string]string{"name": "used"})
	testutil.Eq(t, value(t, res.Samples[1]), 91.0)
	testutil.Eq(t, res.Texts, []string{"nas", ""})
	testutil.Eq(t, res.Status, "warn")

	_, err = s.Query(ctx, "x")
	testutil.Require(t, err != nil && err.Error() == `script output has no value "x"`, err)

	samples, err := s.Instant(ctx, "used")
	testutil.Require(t, err == nil && len(samples) == 1, err)
	testutil.Eq(t, value(t, samples[0]), 91.0)
}

func TestSeriesPoints(t *testing.T) {
	s := newScript(t, config.ScriptOptions{Command: "series.sh"}, 0, nil)
	ctx := context.Background()
	one, three, five := 1.0, 3.0, 5.0

	res, err := s.Query(ctx, "b")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, value(t, res.Samples[0]), 3.0)
	testutil.Eq(t, res.Points, [][]source.Point{{{T: 1700000000, V: &one}, {T: 1700000060, V: &three}}})

	res, err = s.Query(ctx, "*")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(res.Samples) == 3, res)
	testutil.Eq(t, res.Points, [][]source.Point{nil, {{T: 1700000000, V: &one}, {T: 1700000060, V: &three}}, nil})

	res, err = s.Query(ctx, "a")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, res.Points == nil, true)

	// A name that only has a series yields a sample without a current value.
	res, err = s.Query(ctx, "only")
	testutil.Require(t, err == nil, err)
	testutil.Require(t, len(res.Samples) == 1 && res.Samples[0].Value == nil, res)
	testutil.Eq(t, res.Points, [][]source.Point{{{T: 1700000000, V: &five}}})
}

func TestRunsOncePerTick(t *testing.T) {
	countFile := filepath.Join(t.TempDir(), "count")
	s := newScript(t, config.ScriptOptions{Command: "count.sh", Args: []string{countFile}}, 0, nil)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.Query(context.Background(), "n")
		}()
	}
	wg.Wait()
	testutil.Require(t, errs[0] == nil && errs[1] == nil, errs)
	b, err := os.ReadFile(countFile)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, string(b), "run\n")
}

func TestTimeoutKillsGroup(t *testing.T) {
	pgidFile := filepath.Join(t.TempDir(), "pgid")
	s := newScript(t, config.ScriptOptions{Command: "hang.sh", Args: []string{pgidFile}}, 200*time.Millisecond, nil)
	start := time.Now()
	_, err := s.Query(context.Background(), "x")
	testutil.Require(t, err != nil && err.Error() == "script: timeout", err)
	testutil.Require(t, time.Since(start) < time.Second, "took ", time.Since(start))

	waitGroupGone(t, pgidFile)
}

func TestOutputTooLarge(t *testing.T) {
	s := newScript(t, config.ScriptOptions{Command: "spam.sh"}, 0, nil)
	start := time.Now()
	_, err := s.Query(context.Background(), "x")
	testutil.Require(t, err != nil && err.Error() == "script: output too large", err)
	testutil.Require(t, time.Since(start) < 3*time.Second, "took ", time.Since(start))
}

func TestEnvIsolation(t *testing.T) {
	t.Setenv("EZDASH_SECRET_OTHER", "leak")
	s := newScript(t, config.ScriptOptions{Command: "env.sh", Env: map[string]string{"TOKEN": "${EZDASH_SECRET_T}"}}, 0,
		map[string]string{"EZDASH_SECRET_T": "tok123"})
	res, err := s.Query(context.Background(), "*")
	testutil.Require(t, err == nil, err)
	got := map[string]string{}
	for i, smp := range res.Samples {
		got[smp.Labels["name"]] = res.Texts[i]
	}
	testutil.Eq(t, got["TOKEN"], "***") // present, value redacted
	testutil.Eq(t, got["PATH"], "/usr/local/bin:/usr/bin:/bin")
	testutil.Eq(t, got["LANG"], "C.UTF-8")
	testutil.Eq(t, got["EZDASH_SCRIPT_FORMAT"], "1")
	testutil.Require(t, strings.Contains(got["HOME"], "ezdash-script-"), got["HOME"])
	_, err = os.Stat(got["HOME"])
	testutil.Require(t, os.IsNotExist(err), "HOME not removed: ", err)
	_, ok := got["EZDASH_SECRET_OTHER"]
	testutil.Eq(t, ok, false)
	for k, v := range got {
		testutil.Require(t, !strings.Contains(v, "leak"), k, "=", v)
	}
}

func TestSecretRedactedInMessage(t *testing.T) {
	s := newScript(t, config.ScriptOptions{Command: "secret.sh", Env: map[string]string{"TOKEN": "${EZDASH_SECRET_T}"}}, 0,
		map[string]string{"EZDASH_SECRET_T": "tok123"})
	res, err := s.Query(context.Background(), "t")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, res.Message, "login with *** failed")
	testutil.Eq(t, res.Status, "error")
	testutil.Eq(t, res.Texts, []string{"tok=***"})
}

func TestMessageTruncated(t *testing.T) {
	dir := t.TempDir()
	body := "#!/bin/sh\nprintf '{\"version\":1,\"message\":\"" + strings.Repeat("ä", 250) + "\"}'\n"
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "long.sh"), []byte(body), 0o755) == nil)
	s := newScript(t, config.ScriptOptions{Dir: dir, Command: "long.sh"}, 0, nil)
	res, err := s.Query(context.Background(), "*")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, res.Message, strings.Repeat("ä", 200))
}

func copyScript(t *testing.T, dir, name string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(scriptsDir(t), name))
	testutil.Require(t, err == nil, err)
	testutil.Require(t, os.WriteFile(filepath.Join(dir, name), b, 0o755) == nil)
}

func TestSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scripts")
	testutil.Require(t, os.Mkdir(dir, 0o755) == nil)
	copyScript(t, root, "ok.sh") // outside the scripts directory
	testutil.Require(t, os.Symlink("/bin/sh", filepath.Join(dir, "evil.sh")) == nil)
	testutil.Require(t, os.Symlink(filepath.Join(root, "ok.sh"), filepath.Join(dir, "out.sh")) == nil)
	for _, name := range []string{"evil.sh", "out.sh"} {
		s := newScript(t, config.ScriptOptions{Dir: dir, Command: name}, 0, nil)
		_, err := s.Query(context.Background(), "used")
		testutil.Require(t, err != nil && err.Error() == "script: outside scripts directory", name, ": ", err)
	}

	// A symlink that stays inside the directory is fine.
	copyScript(t, dir, "ok.sh")
	testutil.Require(t, os.Symlink("ok.sh", filepath.Join(dir, "in.sh")) == nil)
	s := newScript(t, config.ScriptOptions{Dir: dir, Command: "in.sh"}, 0, nil)
	_, err := s.Query(context.Background(), "used")
	testutil.Require(t, err == nil, err)
}

func TestNotExecutable(t *testing.T) {
	dir := t.TempDir()
	copyScript(t, dir, "ok.sh")
	testutil.Require(t, os.Chmod(filepath.Join(dir, "ok.sh"), 0o644) == nil)
	testutil.Require(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755) == nil)
	for _, c := range []struct{ dir, cmd string }{
		{dir, "ok.sh"}, {dir, "missing.sh"}, {dir, "sub"}, {filepath.Join(dir, "nope"), "ok.sh"},
	} {
		s := newScript(t, config.ScriptOptions{Dir: c.dir, Command: c.cmd}, 0, nil)
		_, err := s.Query(context.Background(), "used")
		testutil.Require(t, err != nil && err.Error() == "script: not found or not executable", c.cmd, ": ", err)
	}
}

func TestExitStatus(t *testing.T) {
	s := newScript(t, config.ScriptOptions{Command: "exit3.sh"}, 0, nil)
	_, err := s.Query(context.Background(), "x")
	testutil.Require(t, err != nil && err.Error() == "script: exit status 3", err)
}

func TestInvalidOutput(t *testing.T) {
	dir := t.TempDir()
	body := "#!/bin/sh\necho '{\"version\":2}'\n"
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "v2.sh"), []byte(body), 0o755) == nil)
	s := newScript(t, config.ScriptOptions{Dir: dir, Command: "v2.sh"}, 0, nil)
	_, err := s.Query(context.Background(), "x")
	testutil.Require(t, err != nil && err.Error() == "script: invalid output: unsupported output version 2 (supported: 1)", err)
}

func TestNewBadSecret(t *testing.T) {
	_, err := New(config.SourceConfig{Name: "s", Script: config.ScriptOptions{Dir: "/x", Command: "a", Env: map[string]string{"T": "${EZDASH_SECRET_MISSING}"}}}, resolver(nil))
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "env T"), err)
}

func waitGroupGone(t *testing.T, pgidFile string) {
	t.Helper()
	b, err := os.ReadFile(pgidFile)
	testutil.Require(t, err == nil, err)
	pgid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	testutil.Require(t, err == nil && pgid > 1, err)
	// Killed processes may linger briefly as zombies until reaped.
	deadline := time.Now().Add(2 * time.Second)
	for {
		err = syscall.Kill(-pgid, 0)
		if errors.Is(err, syscall.ESRCH) || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	testutil.Require(t, errors.Is(err, syscall.ESRCH), "process group still alive: ", err)
}

func TestBackgroundChildHoldingStdout(t *testing.T) {
	pgidFile := filepath.Join(t.TempDir(), "pgid")
	s := newScript(t, config.ScriptOptions{Command: "bg.sh", Args: []string{pgidFile}}, 0, nil)
	start := time.Now()
	res, err := s.Query(context.Background(), "a")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, value(t, res.Samples[0]), 1.0)
	testutil.Require(t, time.Since(start) < 2*time.Second, "took ", time.Since(start))
	waitGroupGone(t, pgidFile)
}

func TestBackgroundChildKilledAfterFailure(t *testing.T) {
	pgidFile := filepath.Join(t.TempDir(), "pgid")
	s := newScript(t, config.ScriptOptions{Command: "bg.sh", Args: []string{pgidFile, "1"}}, 0, nil)
	_, err := s.Query(context.Background(), "a")
	testutil.Require(t, err != nil && err.Error() == "script: exit status 1", err)
	waitGroupGone(t, pgidFile)
}

func TestBackgroundChildWithoutPipesKilled(t *testing.T) {
	pgidFile := filepath.Join(t.TempDir(), "pgid")
	s := newScript(t, config.ScriptOptions{Command: "bgnull.sh", Args: []string{pgidFile}}, 0, nil)
	res, err := s.Query(context.Background(), "a")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, value(t, res.Samples[0]), 1.0)
	waitGroupGone(t, pgidFile)
}

func TestReadOnlyHomeRemoved(t *testing.T) {
	homeFile := filepath.Join(t.TempDir(), "home")
	s := newScript(t, config.ScriptOptions{Command: "rohome.sh", Args: []string{homeFile}}, 0, nil)
	_, err := s.Query(context.Background(), "a")
	testutil.Require(t, err == nil, err)
	b, err := os.ReadFile(homeFile)
	testutil.Require(t, err == nil, err)
	home := strings.TrimSpace(string(b))
	testutil.Require(t, strings.Contains(home, "ezdash-script-"), home)
	_, err = os.Stat(home)
	testutil.Require(t, os.IsNotExist(err), "HOME not removed: ", err)
}

func TestStderrRedactedInLog(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	dir := t.TempDir()
	body := "#!/bin/sh\necho \"bad token $TOKEN\" >&2\nexit 2\n"
	testutil.Require(t, os.WriteFile(filepath.Join(dir, "fail.sh"), []byte(body), 0o755) == nil)
	s := newScript(t, config.ScriptOptions{Dir: dir, Command: "fail.sh", Env: map[string]string{"TOKEN": "${EZDASH_SECRET_T}"}}, 0,
		map[string]string{"EZDASH_SECRET_T": "tok123"})
	_, err := s.Query(context.Background(), "a")
	testutil.Require(t, err != nil && err.Error() == "script: exit status 2", err)
	log := buf.String()
	testutil.Require(t, strings.Contains(log, "bad token ***"), log)
	testutil.Require(t, !strings.Contains(log, "tok123"), log)
}

func TestStderrRedactedBeforeCut(t *testing.T) {
	secret := strings.Repeat("S", 50)
	s := &Script{secrets: []string{secret, "ab"}}
	// A secret straddling the 4 KiB boundary must not leave a fragment.
	pre := strings.Repeat("x", maxStderr-10)
	w := s.stderrWriter()
	_, _ = w.Write([]byte(pre + secret + strings.Repeat("y", 1000)))
	got := s.stderrText(w)
	testutil.Require(t, len(got) <= maxStderr, len(got))
	testutil.Require(t, !strings.Contains(got, "S"), got[len(got)-20:])
	testutil.Require(t, len(got) >= maxStderr-100, len(got))

	// Earlier redactions shrink the text; a partial secret at the end of the
	// captured bytes must not move into the kept part.
	w = s.stderrWriter()
	_, _ = w.Write([]byte(strings.Repeat(secret, 20) + strings.Repeat("x", maxStderr-1000+12) + secret))
	got = s.stderrText(w)
	testutil.Require(t, len(got) <= maxStderr, len(got))
	testutil.Require(t, !strings.Contains(got, "SS"), "fragment left")

	// Short stderr is redacted in full.
	w = s.stderrWriter()
	_, _ = w.Write([]byte("tok ab end"))
	testutil.Eq(t, s.stderrText(w), "tok *** end")
}
