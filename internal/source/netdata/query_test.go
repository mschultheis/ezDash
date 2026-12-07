package netdata

import (
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestParseQuery(t *testing.T) {
	ok := map[string]Query{
		"system.cpu":                {Chart: "system.cpu"},
		"system.ram{used}":          {Chart: "system.ram", Dims: []string{"used"}},
		"system.ram{ used , free }": {Chart: "system.ram", Dims: []string{"used", "free"}},
		"pct(system.ram{used})":     {Chart: "system.ram", Dims: []string{"used"}, Pct: true},
		"sum(abs(net.eth0))":        {Chart: "net.eth0", Sum: true, Abs: true},
		"abs(sum(pct(a-b_c.d)))":    {Chart: "a-b_c.d", Sum: true, Abs: true, Pct: true},
		"  system.cpu  ":            {Chart: "system.cpu"},
	}
	for in, want := range ok {
		got, err := ParseQuery(in)
		testutil.Require(t, err == nil, in, ": ", err)
		testutil.Eq(t, got, want)
	}
	for _, in := range []string{"sum(sum(x))", "x{}", "x{a,}", "x{,a}", "foo(x)", "x y", "", "sum(x", "sum()", "x{a", "x{a}y", "sum(x))", "x{a|b}", "x!"} {
		_, err := ParseQuery(in)
		testutil.Require(t, err != nil, "expected error for ", in)
		testutil.Require(t, strings.HasPrefix(err.Error(), "netdata: invalid query: "), err.Error())
	}
}
