package script

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/source"
	"github.com/mschultheis/ezdash/internal/testutil"
)

func TestParseOutputV1(t *testing.T) {
	out, err := ParseOutput([]byte(`{"version":1,"status":"warn","message":"disk 91%",
		"values":{"used":91,"free.pct":9.5},"texts":{"host":"nas"},
		"series":{"used":[[1700000000,90],[1700000060,91.5]]}}`))
	testutil.Require(t, err == nil, err)
	v90, v915 := 90.0, 91.5
	testutil.Eq(t, out, Output{
		Version: 1, Status: "warn", Message: "disk 91%",
		Values: map[string]float64{"used": 91, "free.pct": 9.5},
		Texts:  map[string]string{"host": "nas"},
		Series: map[string][]source.Point{"used": {{T: 1700000000, V: &v90}, {T: 1700000060, V: &v915}}},
	})
}

func TestParseOutputMinimal(t *testing.T) {
	out, err := ParseOutput([]byte(`{"version":1}`))
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, out.Version, 1)
	testutil.Eq(t, out.Status, "")
	testutil.Eq(t, len(out.Values)+len(out.Texts)+len(out.Series), 0)
}

func TestParseOutputRejects(t *testing.T) {
	var pts []string
	for i := range 1001 {
		pts = append(pts, fmt.Sprintf("[%d,1]", i))
	}
	var many []string
	for i := range 201 {
		many = append(many, fmt.Sprintf(`"v%d":1`, i))
	}
	cases := map[string]struct{ in, want string }{
		"version 2":        {`{"version":2,"values":{"a":1}}`, "unsupported output version 2 (supported: 1)"},
		"no version":       {`{"values":{"a":1}}`, "version is required"},
		"bad name":         {`{"version":1,"values":{"a b":1}}`, `invalid name "a b"`},
		"long name":        {`{"version":1,"values":{"` + strings.Repeat("a", 65) + `":1}}`, "invalid name"},
		"dup name":         {`{"version":1,"values":{"a":1},"texts":{"a":"x"}}`, `duplicate name "a"`},
		"too many points":  {`{"version":1,"series":{"s":[` + strings.Join(pts, ",") + `]}}`, `series "s": more than 1000 points`},
		"string value":     {`{"version":1,"values":{"a":"x"}}`, `value "a": not a number`},
		"null value":       {`{"version":1,"values":{"a":null}}`, `value "a": not a number`},
		"huge value":       {`{"version":1,"values":{"a":1e999}}`, `value "a": not a number`},
		"not json":         {`hello`, "not valid JSON"},
		"trailing":         {`{"version":1} {}`, "not valid JSON"},
		"bad status":       {`{"version":1,"status":"meh"}`, `invalid status "meh"`},
		"long text":        {`{"version":1,"texts":{"t":"` + strings.Repeat("x", 201) + `"}}`, `text "t": longer than 200 characters`},
		"too many":         {`{"version":1,"values":{` + strings.Join(many, ",") + `}}`, "more than 200 values and texts"},
		"bad point":        {`{"version":1,"series":{"s":[[1]]}}`, `series "s": point 0`},
		"fractional time":  {`{"version":1,"series":{"s":[[1.5,1]]}}`, `series "s": point 0`},
		"unknown field":    {`{"version":1,"value":{"a":1}}`, `unknown field "value"`},
		"bad series name":  {`{"version":1,"series":{"a/b":[]}}`, `invalid name "a/b"`},
		"text not string":  {`{"version":1,"texts":{"t":1}}`, `text "t": not a string`},
		"version string":   {`{"version":"1"}`, "version"},
		"series value str": {`{"version":1,"series":{"s":[[1,"x"]]}}`, `series "s": point 0`},
	}
	for name, c := range cases {
		_, err := ParseOutput([]byte(c.in))
		testutil.Require(t, err != nil && strings.Contains(err.Error(), c.want), name, ": ", err)
	}
}

func TestParseOutputTextLengthInCharacters(t *testing.T) {
	_, err := ParseOutput([]byte(`{"version":1,"texts":{"t":"` + strings.Repeat("ä", 200) + `"}}`))
	testutil.Require(t, err == nil, err)
}
