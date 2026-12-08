package server

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/config"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestDashboardJSONM5(t *testing.T) {
	cfg := testConfig()
	cfg.Settings.Search = config.Search{URL: "https://duckduckgo.com/?q={q}"}
	cfg.Pages[0].Groups[0].Tiles[0].Mobile = &config.MobileOpts{W: 3, H: 1}
	cfg.Pages[0].Groups[0].Tiles[0].Keywords = []string{"nas", "backup"}
	cfg.Kiosks = map[string]config.Kiosk{"rack": {Name: "rack", Pages: []string{"Home"},
		Interval: 20 * time.Second, Pause: time.Minute, DetailTimeout: 30 * time.Second, Rows: 4}}
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: cfg}, testStatic)
	_, body := get(t, ts.URL+"/api/dashboard")

	var d struct {
		Pages []struct {
			Groups []struct {
				Tiles []map[string]any
			}
		}
		Kiosks map[string]map[string]any
		Search map[string]any
	}
	testutil.Require(t, json.Unmarshal([]byte(body), &d) == nil, body)
	tiles := d.Pages[0].Groups[0].Tiles
	testutil.Eq(t, tiles[0]["mobile"], map[string]any{"w": 3.0, "h": 1.0, "hide": false})
	testutil.Eq(t, tiles[0]["keywords"], []any{"nas", "backup"})
	mob, has := tiles[1]["mobile"]
	testutil.Require(t, has && mob == nil, "mobile must be present and null: ", body)
	testutil.Eq(t, tiles[1]["keywords"], []any{})
	testutil.Eq(t, d.Kiosks["rack"], map[string]any{"pages": []any{"Home"}, "interval": 20.0, "pause": 60.0, "detailTimeout": 30.0, "rows": 4.0})
	testutil.Eq(t, d.Search["url"], "https://duckduckgo.com/?q={q}")
}

func TestDashboardJSONM5Empty(t *testing.T) {
	ts := newTestServer(t, newFakeEngine(), fakeStore{cfg: testConfig()}, testStatic)
	_, body := get(t, ts.URL+"/api/dashboard")
	var d map[string]any
	testutil.Require(t, json.Unmarshal([]byte(body), &d) == nil, body)
	testutil.Eq(t, d["kiosks"], map[string]any{})
	_, has := d["search"].(map[string]any)
	testutil.Require(t, has, "search must be an object: ", body)
}
