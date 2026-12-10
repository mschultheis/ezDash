// Package version reports the ezDash version.
package version

import (
	"runtime/debug"
	"strings"
)

// Version is set at build time:
//
//	go build -ldflags "-X github.com/mschultheis/ezdash/internal/version.Version=v1.2.3"
//
// Release images and binaries set it from the Git tag.
var Version = ""

// String returns the version set at build time, else the module version
// from the Go build info (set by "go install ...@vX.Y.Z"), else "(devel)".
// A leading "v" (Git tags are vX.Y.Z) is dropped, so the result is the plain
// SemVer version, the same as the image and chart tags.
func String() string {
	if Version != "" {
		return strings.TrimPrefix(Version, "v")
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return "(devel)"
}
