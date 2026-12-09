// Package version reports the ezDash version.
package version

import "runtime/debug"

// Version is set at build time:
//
//	go build -ldflags "-X github.com/mschultheis/ezdash/internal/version.Version=v1.2.3"
//
// Release images and binaries set it from the Git tag.
var Version = ""

// String returns the version set at build time, else the module version
// from the Go build info (set by "go install ...@vX.Y.Z"), else "(devel)".
func String() string {
	if Version != "" {
		return Version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "(devel)"
}
