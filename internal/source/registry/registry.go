// Package registry constructs data sources by their configured type.
package registry

import (
	"fmt"
	"io"
	"sync"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/secrets"
	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/source/httpjson"
	"github.com/mschultheis/ezdash/internal/source/influxdb"
	"github.com/mschultheis/ezdash/internal/source/netdata"
	"github.com/mschultheis/ezdash/internal/source/prometheus"
	"github.com/mschultheis/ezdash/internal/source/script"
	"github.com/mschultheis/ezdash/internal/source/zabbix"
)

// New builds the source for cfg.Type.
func New(cfg config.SourceConfig, r secrets.Resolver) (source.Instant, error) {
	switch cfg.Type {
	case "prometheus":
		c, err := prometheus.New(cfg, r)
		if err != nil {
			return nil, err // avoid a typed-nil interface
		}
		return c, nil
	case "http":
		c, err := httpjson.New(cfg, r)
		if err != nil {
			return nil, err // avoid a typed-nil interface
		}
		return c, nil
	case "script":
		c, err := script.New(cfg, r)
		if err != nil {
			return nil, err // avoid a typed-nil interface
		}
		return c, nil
	case "zabbix":
		c, err := zabbix.New(cfg, r)
		if err != nil {
			return nil, err // avoid a typed-nil interface
		}
		return c, nil
	case "netdata":
		c, err := netdata.New(cfg, r)
		if err != nil {
			return nil, err // avoid a typed-nil interface
		}
		return c, nil
	case "influxdb":
		c, err := influxdb.New(cfg, r)
		if err != nil {
			return nil, err // avoid a typed-nil interface
		}
		return c, nil
	default:
		return nil, fmt.Errorf("source %q: unknown type %q", cfg.Name, cfg.Type)
	}
}

// CloseAll closes every source that implements io.Closer (e.g. an http
// source with a login ends its session), concurrently, and waits for all.
// Sources are closed when they are replaced on reload or at shutdown.
func CloseAll(sources map[string]source.Instant) {
	var wg sync.WaitGroup
	for _, s := range sources {
		if c, ok := s.(io.Closer); ok {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = c.Close()
			}()
		}
	}
	wg.Wait()
}
