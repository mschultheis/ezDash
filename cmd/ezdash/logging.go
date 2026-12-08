package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/mschultheis/ezdash/internal/secrets"
)

// minSecretLen is the shortest secret value the logger redacts; shorter ones
// would mangle ordinary log text.
const minSecretLen = 4

const secretEnvPrefix = "EZDASH_SECRET_"

// newLogger builds the process logger from EZDASH_LOG_FORMAT (text|json) and
// EZDASH_LOG_LEVEL (debug|info|warn|error). Every record passes through a
// redacting handler that knows all EZDASH_SECRET_* values and the ${file:...}
// secrets resolved so far.
func newLogger(w io.Writer, getenv func(string) string) (*slog.Logger, error) {
	return newLoggerWith(w, getenv, secretValues)
}

func newLoggerWith(w io.Writer, getenv func(string) string, values func() []string) (*slog.Logger, error) {
	format := strings.ToLower(strings.TrimSpace(getenv("EZDASH_LOG_FORMAT")))
	if format == "" {
		format = "text"
	}
	var level slog.Level
	switch strings.ToLower(strings.TrimSpace(getenv("EZDASH_LOG_LEVEL"))) {
	case "debug":
		level = slog.LevelDebug
	case "", "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		return nil, fmt.Errorf("EZDASH_LOG_LEVEL: unknown value %q (debug, info, warn or error)", getenv("EZDASH_LOG_LEVEL"))
	}
	opts := &slog.HandlerOptions{Level: level}
	var h slog.Handler
	switch format {
	case "text":
		h = slog.NewTextHandler(w, opts)
	case "json":
		h = slog.NewJSONHandler(w, opts)
	default:
		return nil, fmt.Errorf("EZDASH_LOG_FORMAT: unknown value %q (text or json)", getenv("EZDASH_LOG_FORMAT"))
	}
	return slog.New(secrets.NewRedactHandler(h, values)), nil
}

// secretValues returns every EZDASH_SECRET_* environment value and every
// secret expanded so far, each at least minSecretLen long.
func secretValues() []string {
	var out []string
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.HasPrefix(k, secretEnvPrefix) && len(v) >= minSecretLen {
			out = append(out, v)
		}
	}
	for _, v := range secrets.ProcessSeen() {
		if len(v) >= minSecretLen {
			out = append(out, v)
		}
	}
	return out
}
