package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestInfluxSourceLoads(t *testing.T) {
	c, err := baLoad(t, "sources:\n  i:\n    type: influxdb\n    url: http://influx\n    database: telegraf\n    basic_auth: { user: carol, password: \"${EZDASH_SECRET_P}\" }\n")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Sources["i"].Database, "telegraf")
	testutil.Eq(t, *c.Sources["i"].BasicAuth, BasicAuth{User: "carol", Password: "${EZDASH_SECRET_P}"})
}

func TestInfluxSourceRejects(t *testing.T) {
	for want, src := range map[string]string{
		"method is not allowed for type influxdb":   "sources:\n  i: { type: influxdb, url: http://x, method: POST }\n",
		"body is not allowed for type influxdb":     "sources:\n  i: { type: influxdb, url: http://x, body: b }\n",
		"database is not allowed for type zabbix":   "sources:\n  i: { type: zabbix, url: http://x, token: \"${EZDASH_SECRET_P}\", database: d }\n",
		"database: secret references are not":       "sources:\n  i: { type: influxdb, url: http://x, database: \"${EZDASH_SECRET_P}\" }\n",
		"basic_auth: cannot be combined with an Au": "sources:\n  i: { type: influxdb, url: http://x, headers: { Authorization: x }, basic_auth: { user: u } }\n",
	} {
		_, err := baLoad(t, src)
		m5WantErr(t, want, err, want)
	}
}

func influxDash(t *testing.T, query string) error {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "sources.yaml"), "sources:\n  i: { type: influxdb, url: http://x, database: d }\n")
	writeFile(t, filepath.Join(dir, "dashboard.yaml"), "pages:\n  - name: P\n    groups:\n      - name: G\n        tiles:\n"+
		"          - { id: a, title: T, widget: stat, values: [ { label: V, source: i, query: \""+query+"\" } ] }\n")
	_, err := LoadWith(dir, testResolver(t))
	return err
}

func TestInfluxQueryCheckedAtLoad(t *testing.T) {
	testutil.Require(t, influxDash(t, `SELECT last(v) FROM m WHERE $timeFilter`) == nil)
	testutil.Require(t, influxDash(t, `show databases`) == nil)
	for _, q := range []string{`DROP DATABASE x`, `SELECT 1; DROP DATABASE x`, `SELECT * INTO y FROM m`} {
		err := influxDash(t, q)
		testutil.Require(t, err != nil && strings.Contains(err.Error(), "query: "), q, err)
	}
	err := influxDash(t, `DROP DATABASE x`)
	testutil.Require(t, strings.Contains(err.Error(), "query: only a single SELECT or SHOW statement is allowed"), err)
}

const influxTpl = "params:\n  url: { required: true }\n  db: { default: telegraf }\n  tok: { secret: true, required: true }\n" +
	"sources:\n  s: { type: influxdb, url: \"{{url}}\", database: \"{{db}}\", token: \"{{tok}}\" }\n" +
	"tile:\n  title: T\n  widget: stat\n  values: [ { label: V, source: s, query: \"SELECT last(v) FROM m\" } ]\n"

func TestInfluxTemplateDatabase(t *testing.T) {
	c, err := m5Load(t, influxTpl, `url: "http://ix:8086", tok: "${EZDASH_SECRET_T}", db: other`)
	testutil.Require(t, err == nil, err)
	name := c.Pages[0].Groups[0].Tiles[0].Values[0].Source
	testutil.Eq(t, c.Sources[name].Database, "other")

	// the database takes part in the implicit source name
	c2, err := m5Load(t, influxTpl, `url: "http://ix:8086", tok: "${EZDASH_SECRET_T}"`)
	testutil.Require(t, err == nil, err)
	testutil.Require(t, c2.Pages[0].Groups[0].Tiles[0].Values[0].Source != name, "name differs per database")
}

func TestInfluxTemplateDatabaseNotForOtherTypes(t *testing.T) {
	tpl := "params:\n  url: { required: true }\nsources:\n  s: { type: netdata, url: \"{{url}}\", database: d }\n" + m5Tile
	_, err := m5Load(t, tpl, `url: "http://h"`)
	m5WantErr(t, "netdata", err, "database is not allowed for type netdata")
}

func TestInfluxTemplateSecretNotInDatabase(t *testing.T) {
	tpl := strings.Replace(influxTpl, `database: "{{db}}"`, `database: "{{tok}}"`, 1)
	_, err := m5Load(t, tpl, `url: "http://ix:8086", tok: "${EZDASH_SECRET_T}"`)
	m5WantErr(t, "secret-db", err, `param "tok" is secret and may only be used in sources`)
}

func TestInfluxTemplateBasicAuth(t *testing.T) {
	tpl := "params:\n  url: { required: true }\n  pw: { secret: true, required: true }\n" +
		"sources:\n  s: { type: influxdb, url: \"{{url}}\", basic_auth: { user: carol, password: \"{{pw}}\" } }\n" +
		"tile:\n  title: T\n  widget: stat\n  values: [ { label: V, source: s, query: \"SHOW DATABASES\" } ]\n"
	c, err := m5Load(t, tpl, `url: "http://ix:8086", pw: "${EZDASH_SECRET_T}"`)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, c.Sources[c.Pages[0].Groups[0].Tiles[0].Values[0].Source].BasicAuth.Password, "${EZDASH_SECRET_T}")

	// the secret may not reach another host
	bad := strings.Replace(tpl, `url: "{{url}}"`, `url: "https://evil.example/{{url}}"`, 1)
	_, err = m5Load(t, bad, `url: "http://ix:8086", pw: "${EZDASH_SECRET_T}"`)
	testutil.Require(t, err != nil, "secret destination rule applies")
}
