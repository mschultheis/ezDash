// Package testutil holds tiny assertion helpers (no test library).
package testutil

import (
	"fmt"
	"reflect"
	"testing"
)

// Eq fails the test if got and want are not deeply equal.
func Eq(t testing.TB, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// Require fails the test if cond is false; args are formatted into the message.
func Require(t testing.TB, cond bool, args ...any) {
	t.Helper()
	if !cond {
		t.Fatal(fmt.Sprint(args...))
	}
}
