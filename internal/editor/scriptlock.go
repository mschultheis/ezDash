package editor

import (
	"reflect"

	"github.com/mschultheis/ezdash/internal/config"
)

// Script sources run commands on the server, so the editor shows them but
// never creates, changes or deletes them; they are configured by hand.

// errScriptLocked answers (422) every editor change to a script source.
var errScriptLocked = &ValidationError{Msg: "script sources cannot be created or changed in the editor"}

const scriptType = "script"

// isScript reports whether a source (JSON values) has type script. Used for
// early, friendly answers in the source API; the binding check is
// checkScriptsUnchanged.
func isScript(src map[string]any) bool {
	t, _ := src["type"].(string)
	return t == scriptType
}

// existingScript reports whether doc has a source called name of type
// script.
func existingScript(doc []byte, name string) bool {
	src, err := GetSource(doc, name)
	return err == nil && isScript(src)
}

// loadedScripts returns the script sources of loaded sources, by name, with
// the load-time scripts directory cleared (it depends on where the config
// was loaded from).
func loadedScripts(sources map[string]config.SourceConfig) map[string]config.SourceConfig {
	out := map[string]config.SourceConfig{}
	for name, sc := range sources {
		if sc.Type == scriptType {
			sc.Script.Dir = ""
			out[name] = sc
		}
	}
	return out
}

// checkScriptsUnchanged rejects a candidate config (as loaded by the config
// loader) whose script sources differ from those of the current
// sources.yaml, also as loaded by the loader: added, removed, renamed or
// changed. Both sides come from the loader itself, so YAML tricks that a
// looser decode would read differently (tagged keys, merges, anchors) cannot
// hide a script source. If the current sources.yaml does not load, it
// counts as having no script sources (fail closed: no script source can be
// written then).
func (s *Store) checkScriptsUnchanged(cand *config.Config) error {
	cur, err := config.LoadSources(s.dir, s.r)
	if err != nil {
		cur = nil
	}
	if !reflect.DeepEqual(loadedScripts(cur), loadedScripts(cand.Sources)) {
		return errScriptLocked
	}
	return nil
}
