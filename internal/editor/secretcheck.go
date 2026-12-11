package editor

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/mschultheis/ezdash/internal/config"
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
// file of config directory dir:
//
//   - sources.yaml: header values with secret-like names, URL userinfo
//     passwords and tokens (script sources are locked in the editor, so
//     their env is not checked: that could only block unrelated saves);
//   - ezdash.yaml: auth.login.password_hash, auth.oidc.client_secret;
//   - dashboard.yaml: params of template tiles that the template marks
//     secret: true (templates resolved like the loader: <dir>/widgets, then
//     the built-ins; dir "" means built-ins only).
//
// The error names the field path, never the value. Unparseable YAML and
// unknown templates pass (validation reports them).
func CheckSecrets(dir, name string, content []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil || len(doc.Content) == 0 {
		return nil
	}
	root := doc.Content[0]
	fail := func(path string) error {
		return &ValidationError{Msg: name + ": " + path + ": " + secretMsg}
	}
	if name == "sources.yaml" || name == "ezdash.yaml" {
		// The loader decodes !!binary, so raw node values would not match
		// what it sees; such nodes are refused outright.
		if path, bad := findBinary(root, ""); bad {
			return binaryError(name, path)
		}
	}
	switch name {
	case "sources.yaml":
		for _, sp := range pairs(get(root, "sources")) {
			srcName, src := sp[0].Value, sp[1]
			if u := scalar(get(src, "url")); u != nil && !urlPasswordOK(u.Value) {
				return fail("sources." + srcName + ".url")
			}
			if v := scalar(src, "token"); v != nil && !refOnly.MatchString(v.Value) {
				return fail("sources." + srcName + ".token")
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
	case "dashboard.yaml":
		if path, bad := templateParamSecrets(dir, root); bad {
			return fail(path)
		}
	case "ezdash.yaml":
		if v := scalar(get(get(root, "auth"), "login"), "password_hash"); v != nil && !refOnly.MatchString(v.Value) {
			return fail("auth.login.password_hash")
		}
		if v := scalar(get(get(root, "auth"), "oidc"), "client_secret"); v != nil && !refOnly.MatchString(v.Value) {
			return fail("auth.oidc.client_secret")
		}
	}
	return nil
}

// templateParamSecrets finds the first plaintext value of a secret template
// param in the dashboard root and returns its path.
func templateParamSecrets(dir string, root *yaml.Node) (string, bool) {
	for pi, page := range items(get(root, "pages")) {
		for gi, group := range items(get(page, "groups")) {
			for ti, tile := range items(get(group, "tiles")) {
				tpl := scalar(tile, "template")
				if tpl == nil {
					continue
				}
				secret, ok := config.TemplateSecretParams(dir, tpl.Value)
				if !ok {
					continue
				}
				for _, pp := range pairs(get(tile, "params")) {
					p := pp[0].Value
					if v := scalar(pp[1]); secret[p] && v != nil && !refOnly.MatchString(v.Value) {
						return fmt.Sprintf("pages[%d].groups[%d].tiles[%d].params.%s", pi, gi, ti, p), true
					}
				}
			}
		}
	}
	return "", false
}

// items returns the elements of sequence n (aliases resolved), or nil.
func items(n *yaml.Node) []*yaml.Node {
	n = resolve(n)
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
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

func binaryError(name, path string) error {
	msg := name + ": "
	if path != "" {
		msg += path + ": "
	}
	return &ValidationError{Msg: msg + "binary (!!binary) values are not allowed"}
}

// findBinary reports the path of the first !!binary node (key or value) in
// n. Alias nodes are not followed: their anchors are visited where defined.
func findBinary(n *yaml.Node, path string) (string, bool) {
	if n == nil || n.Kind == yaml.AliasNode {
		return "", false
	}
	if n.Tag == "!!binary" {
		return path, true
	}
	join := func(k string) string {
		if path == "" {
			return k
		}
		return path + "." + k
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			if p, bad := findBinary(c, path); bad {
				return p, true
			}
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			if p, bad := findBinary(c, path+"["+strconv.Itoa(i)+"]"); bad {
				return p, true
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Tag == "!!binary" {
				return path, true
			}
			if p, bad := findBinary(k, path); bad {
				return p, true
			}
			if p, bad := findBinary(v, join(k.Value)); bad {
				return p, true
			}
		}
	}
	return "", false
}

// coreTags are the tags of the YAML core schema (plus merge keys) that the
// loader resolves the same way as a generic decode. Untagged nodes carry
// their resolved core tag.
var coreTags = map[string]bool{
	"!!str": true, "!!int": true, "!!float": true, "!!bool": true, "!!null": true,
	"!!map": true, "!!seq": true, "!!merge": true, "!!timestamp": true,
}

// checkCoreTags rejects any node (key or value) whose tag is outside the
// core schema: local tags (!x), !!binary, !!omap and so on. Struct decoding
// and generic decoding can disagree on such nodes, which would let content
// look different to a guard than to the loader. Unparseable content passes
// (validation reports it).
func checkCoreTags(name string, content []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil
	}
	path, tag, bad := findNonCoreTag(&doc, "")
	if !bad {
		return nil
	}
	if tag == "!!binary" {
		return binaryError(name, path)
	}
	msg := name + ": "
	if path != "" {
		msg += path + ": "
	}
	return &ValidationError{Msg: msg + "YAML tags other than the core ones (!!str, !!int, !!float, !!bool, !!null, !!map, !!seq) are not allowed"}
}

// findNonCoreTag reports the path and tag of the first node outside
// coreTags. Alias nodes are not followed: their anchors are visited where
// defined.
func findNonCoreTag(n *yaml.Node, path string) (string, string, bool) {
	if n == nil || n.Kind == yaml.AliasNode {
		return "", "", false
	}
	if n.Kind != yaml.DocumentNode && !coreTags[n.Tag] {
		return path, n.Tag, true
	}
	join := func(k string) string {
		if path == "" {
			return k
		}
		return path + "." + k
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			if p, t, bad := findNonCoreTag(c, path); bad {
				return p, t, true
			}
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			if p, t, bad := findNonCoreTag(c, path+"["+strconv.Itoa(i)+"]"); bad {
				return p, t, true
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if p, t, bad := findNonCoreTag(k, path); bad {
				return p, t, true
			}
			if p, t, bad := findNonCoreTag(v, join(k.Value)); bad {
				return p, t, true
			}
		}
	}
	return "", "", false
}

// checkSingleDocument rejects content holding more than one YAML document:
// the loader reads only the first, so later ones would be silently ignored
// (and escape the secret guard).
func checkSingleDocument(name string, content []byte) error {
	dec := yaml.NewDecoder(bytes.NewReader(content))
	var n yaml.Node
	if err := dec.Decode(&n); err != nil {
		return nil // empty input or syntax error: validation reports it
	}
	if err := dec.Decode(&n); !errors.Is(err, io.EOF) {
		return &ValidationError{Msg: name + ": only one YAML document is allowed"}
	}
	return nil
}
