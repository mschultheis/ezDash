package zabbix

import (
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestParseQuery(t *testing.T) {
	q, err := ParseQuery("nas01:system.cpu.util")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, q, Query{Host: "nas01", Key: "system.cpu.util"})

	q, err = ParseQuery("win:vfs.fs.size[C:,pused]")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, q, Query{Host: "win", Key: "vfs.fs.size[C:,pused]"})

	q, err = ParseQuery(" h : net.if.in[*] ")
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, q, Query{Host: "h", Key: "net.if.in[*]", Wildcard: true})

	for _, bad := range []string{"", "nohost", ":k", "h:", " : "} {
		_, err := ParseQuery(bad)
		testutil.Require(t, err != nil, "expected error for ", bad)
		testutil.Eq(t, err.Error(), `zabbix: query must be "<host>:<item key>"`)
	}
}
