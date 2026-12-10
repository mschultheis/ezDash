// Command ezdash serves the homelab dashboard.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/mschultheis/ezdash/examples"
	"github.com/mschultheis/ezdash/internal/auth"
	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/editor"
	"github.com/mschultheis/ezdash/internal/engine"
	"github.com/mschultheis/ezdash/internal/metrics"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/server"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/registry"
	"github.com/mschultheis/ezdash/web"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	if len(os.Args) > 1 {
		os.Exit(runSubcommand(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	log, err := newLogger(os.Stderr, os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ezdash:", err)
		os.Exit(1)
	}
	slog.SetDefault(log) // also routes the std log package (config reloads) through slog
	if err := run(log); err != nil {
		log.Error("ezdash failed", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	configDir := env("EZDASH_CONFIG_DIR", "/config")
	seedDir := env("EZDASH_SEED_DIR", "/seed")
	listen := env("EZDASH_LISTEN", ":8080")

	exampleFS, err := fs.Sub(examples.Config, "config")
	if err != nil {
		return err
	}
	seeded, err := config.SeedIfEmpty(configDir, seedDir, exampleFS)
	if err != nil {
		return errors.New("seeding config dir " + configDir + ": " + err.Error())
	}
	if seeded {
		log.Info("seeded empty config dir", "dir", configDir)
	}

	store := config.OpenStore(configDir)
	cfg, loadErr := store.Current()
	if cfg == nil {
		log.Warn("config invalid, serving degraded", "dir", configDir, "err", loadErr)
	}
	warnAuthInactive(log, cfg)
	warnTrustAll(log, cfg)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	resolver := secrets.FromEnv()
	eng := engine.New(time.Now)
	// Discovery providers and their platform health; the first discovered
	// tiles are published once Watch below has registered.
	disc := newDiscoveryRunner(ctx, log, store, eng.SetHealth)
	disc.Sync()
	var live liveSources
	srcs := buildSources(log, cfg, resolver)
	live.swap(srcs)
	eng.Apply(cfg, srcs)
	defer live.closeAll() // end login sessions on shutdown
	go eng.Run(ctx)
	hist, waitHistory := setupHistory(ctx, log, eng, configDir, cfg)
	defer func() { stop(); waitHistory() }() // flush history on every return path

	static, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	authSvc, err := auth.New(authSettings(store, configDir, resolver, time.Now), resolver,
		filepath.Join(configDir, ".ezdash", "session.key"), time.Now)
	if err != nil {
		return err
	}
	if err := authSvc.EnableKiosk(filepath.Join(configDir, ".ezdash", "kiosk-tokens.json")); err != nil {
		return err
	}
	if authSvc.NoAuthAcknowledged() {
		log.Info("authentication disabled on purpose (auth.mode: none); dashboard is viewable by anyone who can reach it, editing is disabled")
	}
	edStore := editor.NewStore(configDir, resolver, time.Now)
	edStore.SetDiscovery(func() editor.Discovery {
		items, status := store.Discovered()
		return editor.Discovery{Providers: disc.Status(), Items: items, Status: status}
	})
	srv := server.New(eng, store, configDir, static, server.WithLogger(log), server.WithAuth(authSvc),
		server.WithEditor(edStore))

	var lastReloadErr string // only touched from the Watch goroutine
	go store.Watch(ctx, 2*time.Second, func(c *config.Config) {
		srcs := buildSources(log, c, resolver)
		old := live.swap(srcs)
		eng.Apply(c, srcs)
		go registry.CloseAll(old) // replaced sources end their sessions
		metrics.ConfigReloads.Inc("ok")
		lastReloadErr = ""
		reloadHistory(log, hist, c)
		warnAuthInactive(log, c)
		warnTrustAll(log, c)
		disc.Sync() // restarts the providers only if discovery settings changed
		srv.NotifyConfig()
	}, func(err error) {
		metrics.ConfigReloads.Inc("error") // every failed attempt counts
		// Open dashboards reload /api/dashboard and show the config error;
		// notify only when the error text changed.
		if msg := err.Error(); msg != lastReloadErr {
			lastReloadErr = msg
			srv.NotifyConfig()
		}
	})

	hs := &http.Server{
		Addr:              listen,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		// Request contexts derive from ctx, so long-lived SSE streams end on
		// SIGINT/SIGTERM instead of blocking Shutdown.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	errCh := make(chan error, 2)
	go func() { errCh <- hs.ListenAndServe() }()
	if addr := os.Getenv("EZDASH_METRICS_LISTEN"); addr != "" {
		go func() {
			if err := metricsListener(ctx, log, addr, server.MetricsHandler(store, metrics.Default.Handler())); err != nil {
				errCh <- err // a clean stop on shutdown must not end run early
			}
		}()
	}
	log.Info("ezdash listening", "addr", listen, "config", configDir)

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := hs.Shutdown(sctx); err != nil {
		_ = hs.Close()
		return err
	}
	return nil
}

// buildSources constructs every configured source. A source that fails to
// build is logged (name and type only, never URL or headers) and omitted; its
// tiles then report an error from the engine.
func buildSources(log *slog.Logger, c *config.Config, r secrets.Resolver) map[string]source.Instant {
	out := map[string]source.Instant{}
	if c == nil {
		return out
	}
	for name, sc := range c.Sources {
		s, err := registry.New(sc, r)
		if err != nil {
			log.Error("source unavailable", "source", name, "type", sc.Type, "err", secrets.Redact(err.Error()))
			continue
		}
		out[name] = s
	}
	return out
}

// liveSources holds the sources the engine currently uses, so they can be
// closed when a reload replaces them and at shutdown.
type liveSources struct {
	mu  sync.Mutex
	cur map[string]source.Instant
}

// swap stores next as the live sources and returns the previous ones.
func (l *liveSources) swap(next map[string]source.Instant) map[string]source.Instant {
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := l.cur
	l.cur = next
	return prev
}

func (l *liveSources) closeAll() { registry.CloseAll(l.swap(nil)) }
