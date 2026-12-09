package version

import "testing"

func TestStringPrefersBuildTimeVersion(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })

	Version = "v1.2.3"
	if got := String(); got != "v1.2.3" {
		t.Fatalf("String() = %q, want v1.2.3", got)
	}
	Version = ""
	if got := String(); got == "" {
		t.Fatal("String() is empty without a build-time version")
	}
}
