package jsonpath

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mschultheis/ezdash/internal/testutil"
)

const testDoc = `{"cpu":12.5,"up":true,"ver":"1.2","items":[{"name":"a","sync":"Synced","cpu":"3"},{"name":"b","sync":"OutOfSync","cpu":5}],"disks":{"sda":{"used":7},"sdb":{"used":9}},"n":null,"tags":["x","y"]}`

func decode(t *testing.T) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(testDoc), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func L(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func TestEval(t *testing.T) {
	doc := decode(t)
	tests := []struct {
		expr string
		want []Match
	}{
		{"$.cpu", []Match{{12.5, L()}}},
		{`$["ver"]`, []Match{{"1.2", L()}}},
		{"$.up", []Match{{true, L()}}},
		{"$.n", []Match{{nil, L()}}},
		{"$.items[-1].name", []Match{{"b", L()}}},
		{"$.items[0].name", []Match{{"a", L()}}},
		{"$.items[5].name", []Match{}},
		{"$.items[-3].name", []Match{}},
		{"$.items[*].cpu", []Match{{"3", L("index", "0")}, {5.0, L("index", "1")}}},
		{"$.items[*].cpu by @.name", []Match{{"3", L("name", "a")}, {5.0, L("name", "b")}}},
		{"$.items.*.cpu", []Match{{"3", L("index", "0")}, {5.0, L("index", "1")}}},
		{"$.disks.*.used", []Match{{7.0, L("key", "sda")}, {9.0, L("key", "sdb")}}},
		{"$.disks.*.used by @.used", []Match{{7.0, L("name", "7")}, {9.0, L("name", "9")}}},
		{"$.tags[*]", []Match{{"x", L("index", "0")}, {"y", L("index", "1")}}},
		{`$.items[?(@.sync == "Synced")].name`, []Match{{"a", L()}}},
		{`$.items[?(@.sync != "Synced")].name by @.name`, []Match{{"b", L("name", "b")}}},
		{`$.items[?(@.sync == "Synced")] | count`, []Match{{1.0, L()}}},
		{`$.items[?(@.cpu > 4)].name`, []Match{{"b", L()}}},
		{`$.items[?(@.cpu >= 5)].name`, []Match{{"b", L()}}},
		{`$.items[?(@.cpu < 5)].name`, []Match{}},
		{`$.items[?(@.cpu <= 5)].name`, []Match{{"b", L()}}},
		{`$.items[?(@.cpu == 3)].name`, []Match{}}, // numeric string vs number: no match
		{`$.items[?(@.nope == 3)].name`, []Match{}},
		{`$.items[?(@.name == "a")] | count`, []Match{{1.0, L()}}},
		{`$[?(@ == 1)]`, []Match{}},
		{"$.items[*].cpu | sum", []Match{{8.0, L()}}},
		{"$.items[*].cpu | avg", []Match{{4.0, L()}}},
		{"$.items[*].cpu | min", []Match{{3.0, L()}}},
		{"$.items[*].cpu | max", []Match{{5.0, L()}}},
		{"$.items[*].cpu | count", []Match{{2.0, L()}}},
		{"$.items[*].name | sum", []Match{{nil, L()}}},
		{"$.missing | count", []Match{{0.0, L()}}},
		{"$.missing | max", []Match{{nil, L()}}},
		{"$.missing", []Match{}},
		{"$.cpu.x", []Match{}},
		{"$", []Match{{doc, L()}}},
		{"$.items[*].cpu|sum", []Match{{8.0, L()}}},
	}
	for _, tc := range tests {
		t.Run(tc.expr, func(t *testing.T) {
			e, err := Parse(tc.expr)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got, err := e.Eval(doc)
			if err != nil {
				t.Fatalf("eval: %v", err)
			}
			testutil.Eq(t, got, tc.want)
		})
	}
}

func TestParseErrors(t *testing.T) {
	for _, s := range []string{
		"", "cpu", "$.items[", "$.a | median", "$.a by name", "$[?(@.a ~ 1)]",
		"$.a by @.b | sum", "$.a by @.b", "$.a[?(@.x ==)]", `$.a[?(@.x == "u)]`,
		"$.a[x]", "$.", "$..a", "$.a |", "$.a | sum extra", "$[?(@.a == 1]", "$.a[1.5]",
		"$.a[?(@.x == tru)]",
	} {
		_, err := Parse(s)
		if err == nil {
			t.Errorf("Parse(%q): expected error", s)
		}
	}
	_, err := Parse("$." + strings.Repeat("a", 600))
	testutil.Require(t, err != nil, "expected length error")
}

func TestErrorsMentionPositionNotDocument(t *testing.T) {
	_, err := Parse("$.items[")
	testutil.Require(t, err != nil, "expected error")
	testutil.Require(t, strings.Contains(err.Error(), "position"), err.Error())
}

func TestTooManyMatches(t *testing.T) {
	arr := make([]any, 10001)
	for i := range arr {
		arr[i] = float64(i)
	}
	e, err := Parse("$.a[*]")
	testutil.Require(t, err == nil, err)
	_, err = e.Eval(map[string]any{"a": arr})
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "too many matches"), err)

	e, _ = Parse("$.a[*] | count")
	_, err = e.Eval(map[string]any{"a": arr})
	testutil.Require(t, err != nil && strings.Contains(err.Error(), "too many matches"), err)

	got, err := mustEval(t, "$.a[*] | count", map[string]any{"a": arr[:10000]})
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got[0].Value, 10000.0)
}

func mustEval(t *testing.T, expr string, doc any) ([]Match, error) {
	t.Helper()
	e, err := Parse(expr)
	if err != nil {
		t.Fatal(err)
	}
	return e.Eval(doc)
}

func TestNameLabelFormats(t *testing.T) {
	doc := map[string]any{"l": []any{
		map[string]any{"n": true, "v": 1.0},
		map[string]any{"n": 2.5, "v": 2.0},
		map[string]any{"v": 3.0},
	}}
	got, err := mustEval(t, "$.l[*].v by @.n", doc)
	testutil.Require(t, err == nil, err)
	testutil.Eq(t, got, []Match{{1.0, L("name", "true")}, {2.0, L("name", "2.5")}, {3.0, L()}})
}

func TestAggregateOverflowIsNil(t *testing.T) {
	doc := map[string]any{"a": []any{1e308, 1e308}}
	for _, agg := range []string{"sum", "avg"} {
		got, err := mustEval(t, "$.a[*] | "+agg, doc)
		testutil.Require(t, err == nil, err)
		testutil.Eq(t, got, []Match{{nil, L()}})
	}
}

func TestNumericStringsPlainDecimalOnly(t *testing.T) {
	for _, s := range []string{"0x1p4", "Inf", "-inf", "NaN", "1_0", "0x10", "infinity", ""} {
		got, err := mustEval(t, "$.a[*] | sum", map[string]any{"a": []any{s}})
		testutil.Require(t, err == nil, err)
		testutil.Eq(t, got, []Match{{nil, L()}})
	}
	got, _ := mustEval(t, "$.a[*] | sum", map[string]any{"a": []any{"1e2", " 2.5 ", "-3"}})
	testutil.Eq(t, got, []Match{{99.5, L()}})
}

func TestObjectOrderSorted(t *testing.T) {
	obj := map[string]any{}
	for _, k := range []string{"e", "b", "d", "a", "c", "g", "f"} {
		obj[k] = map[string]any{"v": k}
	}
	doc := map[string]any{"o": obj}
	var want []Match
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		want = append(want, Match{k, L("key", k)})
	}
	got, _ := mustEval(t, "$.o.*.v", doc)
	for i := range got {
		got[i].Value = got[i].Labels["key"]
	}
	testutil.Eq(t, got, want)

	got, _ = mustEval(t, `$.o[?(@.v != "zz")].v`, doc)
	var vals []any
	for _, m := range got {
		vals = append(vals, m.Value)
	}
	testutil.Eq(t, vals, []any{"a", "b", "c", "d", "e", "f", "g"})
}

func TestMinMaxUnaffectedByOverflow(t *testing.T) {
	doc := map[string]any{"a": []any{1e308, 1e308}}
	for _, agg := range []string{"min", "max"} {
		got, err := mustEval(t, "$.a[*] | "+agg, doc)
		testutil.Require(t, err == nil, err)
		testutil.Eq(t, got, []Match{{1e308, L()}})
	}
}

func TestSingle(t *testing.T) {
	for expr, want := range map[string]bool{
		"$.a":                  true,
		"$.a.b[0]":             true,
		`$["a"].b`:             true,
		"$.items[*]":           false,
		"$.items[*].x":         false,
		"$.items[?(@.x == 1)]": false,
		"$.items[*] | count":   false,
		"$.a | sum":            false,
	} {
		e, err := Parse(expr)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		if e.Single() != want {
			t.Errorf("Single(%q) = %v, want %v", expr, e.Single(), want)
		}
	}
}
