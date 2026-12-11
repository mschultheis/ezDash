package editor

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func src(extra string) []byte {
	return []byte("sources:\n  vm:\n    type: prometheus\n" + extra)
}

func TestCheckSecrets(t *testing.T) {
	const msg = "secret fields only accept ${EZDASH_SECRET_…} or ${file:…} references"
	bad := []struct {
		name, path, secret string
		content            []byte
	}{
		{"sources.yaml", "sources.vm.headers.Authorization", "abc", src("    url: http://vm\n    headers:\n      Authorization: Bearer abc\n")},
		{"sources.yaml", "sources.vm.headers.X-Api-Key", "k123", src("    url: http://vm\n    headers:\n      X-Api-Key: k123\n")},
		{"sources.yaml", "sources.vm.headers.Cookie", "sid", src("    url: http://vm\n    headers:\n      Cookie: \"${EZDASH_SECRET_C} sid\"\n")},
		{"sources.yaml", "sources.vm.headers.Authorization", "zz", src("    url: http://vm\n    headers:\n      Authorization: Bearer zz ${EZDASH_SECRET_T}\n")},
		{"sources.yaml", "sources.vm.headers.Token", "4711", src("    url: http://vm\n    headers:\n      Token: 4711\n")},
		{"sources.yaml", "sources.vm.headers.Authorization", "aliased", src("    url: http://vm\n    x: &a aliased\n    headers:\n      Authorization: *a\n")},
		{"sources.yaml", "sources.vm.url", "pw", src("    url: https://u:pw@h\n")},
		{"sources.yaml", "sources.vm.url", "pw2", src("    url: https://u:pw2${EZDASH_SECRET_P}@h/x\n")},
		{"ezdash.yaml", "auth.login.password_hash", "$2a$10$abcdef", []byte("auth:\n  login:\n    username: a\n    password_hash: $2a$10$abcdef\n")},
		{"ezdash.yaml", "auth.oidc.client_secret", "plain-oidc-secret", []byte("auth:\n  oidc:\n    issuer: https://auth.example.com\n    client_id: x\n    client_secret: plain-oidc-secret\n")},
	}
	for _, c := range bad {
		err := CheckSecrets("", c.name, c.content)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("%s %q: want ValidationError, got %v", c.name, c.content, err)
		}
		testutil.Eq(t, ve.Msg, c.name+": "+c.path+": "+msg)
		testutil.Require(t, !strings.Contains(err.Error(), c.secret), "secret in message: ", err)
	}

	good := []struct {
		name    string
		content []byte
	}{
		{"sources.yaml", src("    url: http://vm\n    headers:\n      Authorization: Bearer ${EZDASH_SECRET_T}\n")},
		{"sources.yaml", src("    url: http://vm\n    headers:\n      Authorization: ${file:/secrets/t}\n")},
		{"sources.yaml", src("    url: http://vm\n    headers:\n      X-Api-Key: ${EZDASH_SECRET_A}${EZDASH_SECRET_B}\n")},
		{"sources.yaml", src("    url: http://vm\n    headers:\n      X-Scope-OrgID: tenant\n")},
		{"sources.yaml", src("    url: https://u:${EZDASH_SECRET_P}@h\n")},
		{"sources.yaml", src("    url: https://u@h/a:b@c\n")},
		{"sources.yaml", src("    url: http://vm:8428/x?a=b:c@d\n")},
		{"sources.yaml", []byte("sources: {}\n")},
		{"sources.yaml", []byte("")},
		{"sources.yaml", []byte("sources: [\n")}, // syntax error: reported by validation
		{"ezdash.yaml", []byte("auth:\n  login:\n    username: a\n    password_hash: ${EZDASH_SECRET_H}\n")},
		{"ezdash.yaml", []byte("auth:\n  login:\n    username: a\n    password_hash: null\n")},
		{"ezdash.yaml", []byte("auth:\n  oidc:\n    issuer: https://auth.example.com\n    client_id: x\n    client_secret: ${file:/secrets/oidc}\n")},
		{"ezdash.yaml", []byte("title: x\n")},
		{"dashboard.yaml", []byte("token: plain\n")},
	}
	for _, c := range good {
		if err := CheckSecrets("", c.name, c.content); err != nil {
			t.Errorf("%s %q: unexpected %v", c.name, c.content, err)
		}
	}
}

func tplTile(tpl, params string) []byte {
	return []byte("pages:\n  - groups:\n      - tiles:\n          - id: a\n            widget: link\n            href: http://a\n          - template: " + tpl + "\n            params: " + params + "\n")
}

func TestCheckSecretsM2M3(t *testing.T) {
	const msg = "secret fields only accept ${EZDASH_SECRET_…} or ${file:…} references"
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "widgets"), 0o755))
	// User template with its own secret param, and an override of a
	// built-in whose token is not secret (the user file wins, like the loader).
	must(t, os.WriteFile(filepath.Join(dir, "widgets", "mine.yaml"), []byte(
		"ezdash_template: 1\nparams:\n  pw: {secret: true}\n  host: {}\nsources:\n  s: {type: netdata, url: \"http://{{host}}\", token: \"{{pw}}\"}\ntile: {widget: stat, values: [{source: s, query: q}]}\n"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "widgets", "netdata-host.yaml"), []byte(
		"ezdash_template: 1\nparams:\n  url: {}\n  token: {}\nsources:\n  nd: {type: netdata, url: \"{{url}}\"}\ntile: {widget: stat, values: [{source: nd, query: q}]}\n"), 0o644))

	bad := []struct {
		name, path, secret string
		content            []byte
	}{
		{"sources.yaml", "sources.zbx.token", "abc", []byte("sources:\n  zbx:\n    type: zabbix\n    url: http://z\n    token: abc\n")},
		{"sources.yaml", "sources.zbx.token", "abc", []byte("sources:\n  zbx:\n    type: zabbix\n    url: http://z\n    token: \"abc${EZDASH_SECRET_Z}\"\n")},
		{"dashboard.yaml", "pages[0].groups[0].tiles[1].params.token", "abc", tplTile("zabbix-host", "{url: http://z, host: web1, token: abc}")},
		{"dashboard.yaml", "pages[0].groups[0].tiles[1].params.pw", "plain", tplTile("mine", "{host: h, pw: plain}")},
	}
	for _, c := range bad {
		err := CheckSecrets(dir, c.name, c.content)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("%s %q: want ValidationError, got %v", c.name, c.content, err)
		}
		testutil.Eq(t, ve.Msg, c.name+": "+c.path+": "+msg)
		testutil.Require(t, !strings.Contains(err.Error(), c.secret), "secret in message: ", err)
	}

	good := []struct {
		name    string
		content []byte
	}{
		{"sources.yaml", []byte("sources:\n  zbx:\n    type: zabbix\n    url: http://z\n    token: ${EZDASH_SECRET_Z}\n")},
		{"sources.yaml", []byte("sources:\n  nd:\n    type: netdata\n    url: http://n\n    token: ${file:/run/secrets/nd}\n")},
		{"sources.yaml", []byte("sources:\n  s:\n    type: script\n    command: a.sh\n    env: {MODE: fast, API_TOKEN: \"${EZDASH_SECRET_A}\"}\n")},
		// Script env is not checked: script sources are locked in the editor,
		// so a check could only block saves of unrelated changes.
		{"sources.yaml", []byte("sources:\n  s:\n    type: script\n    command: a.sh\n    env:\n      API_TOKEN: s3cr3t\n")},
		{"dashboard.yaml", tplTile("zabbix-host", "{url: http://z, host: web1, token: \"${EZDASH_SECRET_Z}\"}")},
		{"dashboard.yaml", tplTile("zabbix-host", "{url: http://z, host: web1}")},
		{"dashboard.yaml", tplTile("netdata-host", "{url: http://n, token: plain-not-secret-here}")}, // user override: not secret
		{"dashboard.yaml", tplTile("mine", "{host: web1, pw: \"${EZDASH_SECRET_P}\"}")},
		{"dashboard.yaml", tplTile("unknown-tpl", "{token: abc}")}, // validation reports the unknown template
		{"dashboard.yaml", tplTile("../etc", "{token: abc}")},      // invalid name: validation reports it
	}
	for _, c := range good {
		if err := CheckSecrets(dir, c.name, c.content); err != nil {
			t.Errorf("%s %q: unexpected %v", c.name, c.content, err)
		}
	}
	// Without a config dir only the built-ins are known.
	testutil.Require(t, CheckSecrets("", "dashboard.yaml", tplTile("netdata-host", "{url: http://n, token: abc}")) != nil)
}
