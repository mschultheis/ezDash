package editor

import (
	"reflect"

	"gopkg.in/yaml.v3"
)

// Script sources run commands on the server, so the editor shows them but
// never creates, changes or deletes them; they are configured by hand.

// errScriptLocked answers (422) every editor change to a script source.
var errScriptLocked = &ValidationError{Msg: "script sources cannot be created or changed in the editor"}

const scriptType = "script"

// isScript reports whether a source (JSON values) has type script.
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

// decodedScripts decodes the script sources of a sources.yaml, by name. ok is
// false if content does not decode.
func decodedScripts(content []byte) (map[string]any, bool) {
	var doc struct {
		Sources map[string]any `yaml:"sources"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, false
	}
	out := map[string]any{}
	for name, v := range doc.Sources {
		if m, ok := v.(map[string]any); ok && isScript(m) {
			out[name] = m
		}
	}
	return out, true
}

// checkScriptsUnchanged rejects a new sources.yaml whose script sources
// differ from the current ones after decoding: added, removed, renamed or
// changed. Formatting, comments and key order inside a script block do not
// count. Content that does not decode passes (validation rejects it).
func checkScriptsUnchanged(cur, content []byte) error {
	after, ok := decodedScripts(content)
	if !ok {
		return nil
	}
	before, _ := decodedScripts(cur) // an undecodable current file has none
	if before == nil {
		before = map[string]any{}
	}
	if !reflect.DeepEqual(before, after) {
		return errScriptLocked
	}
	return nil
}
