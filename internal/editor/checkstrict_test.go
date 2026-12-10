package editor

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mschultheis/ezdash/internal/testutil"
)

// I1: the loader accepts older check forms in dashboard.yaml with a
// warning, but the editor does not write new ones.
func TestEditorRejectsLegacyChecks(t *testing.T) {
	for _, check := range []string{`{http: "http://x", tcp: "x:1"}`, `{}`} {
		s, dir := newTestStore(t, time.Second)
		_, v, _ := s.Read("dashboard.yaml")
		_, err := s.Write("dashboard.yaml", v, []byte(validDashboard+"            check: "+check+"\n"))
		wantValidationError(t, err, check)
		testutil.Eq(t, readFile(t, filepath.Join(dir, "dashboard.yaml")), validDashboard)
	}
}
