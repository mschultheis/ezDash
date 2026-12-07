package editor

import (
	"errors"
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
	}
	for _, c := range bad {
		err := CheckSecrets(c.name, c.content)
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
		{"ezdash.yaml", []byte("title: x\n")},
		{"dashboard.yaml", []byte("token: plain\n")},
	}
	for _, c := range good {
		if err := CheckSecrets(c.name, c.content); err != nil {
			t.Errorf("%s %q: unexpected %v", c.name, c.content, err)
		}
	}
}
