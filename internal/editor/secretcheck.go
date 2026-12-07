package editor

import (
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const secretMsg = "secret fields only accept ${EZDASH_SECRET_…} or ${file:…} references"

// secretHeader matches header names whose values are secrets (same list as
// the schema's x-ezdash-secret-keys).
var secretHeader = regexp.MustCompile(`(?i)authorization|token|key|secret|pass|cookie|auth`)

// refOnly accepts one or more ${...} references, optionally preceded by a
// single word and a space (e.g. "Bearer ").
var refOnly = regexp.MustCompile(`^(?:[A-Za-z]+ )?(?:\$\{[^{}]+\})+$`)

// CheckSecrets rejects plaintext values in secret fields of an editable
// file: header values with secret-like names and URL userinfo passwords in
// sources.yaml, auth.login.password_hash in ezdash.yaml. The error names the
// field path, never the value. Unparseable YAML passes (validation reports
// it).
func CheckSecrets(name string, content []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil || len(doc.Content) == 0 {
		return nil
	}
	root := doc.Content[0]
	fail := func(path string) error {
		return &ValidationError{Msg: name + ": " + path + ": " + secretMsg}
	}
	switch name {
	case "sources.yaml":
		for _, sp := range pairs(get(root, "sources")) {
			srcName, src := sp[0].Value, sp[1]
			if u := scalar(get(src, "url")); u != nil && !urlPasswordOK(u.Value) {
				return fail("sources." + srcName + ".url")
			}
			for _, hp := range pairs(get(src, "headers")) {
				h := hp[0].Value
				if !secretHeader.MatchString(h) {
					continue
				}
				if v := scalar(hp[1]); v != nil && !refOnly.MatchString(v.Value) {
					return fail("sources." + srcName + ".headers." + h)
				}
			}
		}
	case "ezdash.yaml":
		if v := scalar(get(get(root, "auth"), "login"), "password_hash"); v != nil && !refOnly.MatchString(v.Value) {
			return fail("auth.login.password_hash")
		}
	}
	return nil
}

// urlPasswordOK reports whether the userinfo password of u, if any, is a
// reference. Parsed by hand: net/url rejects ${...} in userinfo.
func urlPasswordOK(u string) bool {
	_, rest, ok := strings.Cut(u, "://")
	if !ok {
		return true
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	at := strings.LastIndexByte(rest, '@')
	if at < 0 {
		return true
	}
	_, pw, hasPW := strings.Cut(rest[:at], ":")
	return !hasPW || refOnly.MatchString(pw)
}

func resolve(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// pairs returns the key/value pairs of mapping n, expanding aliases and
// "<<" merge keys. Non-mappings yield nothing.
func pairs(n *yaml.Node) [][2]*yaml.Node {
	return pairsDepth(n, 0)
}

func pairsDepth(n *yaml.Node, depth int) [][2]*yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.MappingNode || depth > 16 {
		return nil
	}
	var out [][2]*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := resolve(n.Content[i]), n.Content[i+1]
		if k.Tag == "!!merge" || (k.Value == "<<" && k.Style == 0 && k.Tag != "!!str") {
			v = resolve(v)
			if v != nil && v.Kind == yaml.SequenceNode {
				for _, m := range v.Content {
					out = append(out, pairsDepth(m, depth+1)...)
				}
			} else {
				out = append(out, pairsDepth(v, depth+1)...)
			}
			continue
		}
		out = append(out, [2]*yaml.Node{k, v})
	}
	return out
}

// get returns the value for key in mapping n (last match wins), or nil.
func get(n *yaml.Node, key string) *yaml.Node {
	var v *yaml.Node
	for _, p := range pairs(n) {
		if p[0].Value == key {
			v = p[1]
		}
	}
	return v
}

// scalar returns the non-null scalar at n (or at n's key path), or nil.
func scalar(n *yaml.Node, path ...string) *yaml.Node {
	for _, k := range path {
		n = get(n, k)
	}
	n = resolve(n)
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return nil
	}
	return n
}
