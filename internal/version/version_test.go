package version

import "testing"

func TestStringPrefersBuildTimeVersion(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })

	Version = "1.2.3"
	if got := String(); got != "1.2.3" {
		t.Fatalf("String() = %q, want 1.2.3", got)
	}
	Version = ""
	if got := String(); got == "" {
		t.Fatal("String() is empty without a build-time version")
	}
}

func TestStringDropsTagPrefix(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })

	Version = "v1.2.3-rc.1"
	if got := String(); got != "1.2.3-rc.1" {
		t.Fatalf("String() = %q, want 1.2.3-rc.1", got)
	}
}
