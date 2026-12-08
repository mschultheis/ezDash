package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func envMap(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestNewLoggerFormats(t *testing.T) {
	var buf bytes.Buffer
	log, err := newLoggerWith(&buf, envMap(map[string]string{"EZDASH_LOG_FORMAT": "json"}), func() []string { return nil })
	if err != nil {
		t.Fatal(err)
	}
	log.Info("hello", "k", "v")
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("not JSON: %q: %v", buf.String(), err)
	}
	for _, k := range []string{"time", "level", "msg"} {
		if _, ok := rec[k]; !ok {
			t.Errorf("missing key %q in %v", k, rec)
		}
	}

	buf.Reset()
	log, err = newLogger(&buf, envMap(map[string]string{"EZDASH_LOG_LEVEL": "warn"}))
	if err != nil {
		t.Fatal(err)
	}
	log.Info("dropped")
	log.Warn("kept")
	if strings.Contains(buf.String(), "dropped") || !strings.Contains(buf.String(), "level=WARN msg=kept") {
		t.Fatalf("level warn: %q", buf.String())
	}
}

func TestNewLoggerDefaultsAndErrors(t *testing.T) {
	var buf bytes.Buffer
	log, err := newLogger(&buf, envMap(nil))
	if err != nil {
		t.Fatal(err)
	}
	log.Debug("no")
	log.Info("yes")
	if strings.Contains(buf.String(), "no") || !strings.Contains(buf.String(), "msg=yes") {
		t.Fatalf("defaults: %q", buf.String())
	}
	_, err = newLogger(&buf, envMap(map[string]string{"EZDASH_LOG_FORMAT": "xml"}))
	if err == nil || err.Error() != `EZDASH_LOG_FORMAT: unknown value "xml" (text or json)` {
		t.Fatalf("format error = %v", err)
	}
	_, err = newLogger(&buf, envMap(map[string]string{"EZDASH_LOG_LEVEL": "loud"}))
	if err == nil || !strings.Contains(err.Error(), "EZDASH_LOG_LEVEL") {
		t.Fatalf("level error = %v", err)
	}
}

func TestSecretValuesFromEnv(t *testing.T) {
	t.Setenv("EZDASH_SECRET_LONGENOUGH", "abcd1234")
	t.Setenv("EZDASH_SECRET_SHORT", "abc")
	var got []string
	got = secretValues()
	has := func(v string) bool {
		for _, g := range got {
			if g == v {
				return true
			}
		}
		return false
	}
	if !has("abcd1234") || has("abc") {
		t.Fatalf("secretValues = %v", got)
	}
}
