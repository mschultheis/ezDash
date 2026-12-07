package config

// TemplateSecretParams returns the params of widget template name that are
// marked secret: true. The template is resolved like the loader does:
// <dir>/widgets/<name>.yaml first, then the built-in of that name; dir ""
// means built-ins only. ok is false for an invalid name and for a template
// that does not exist or does not parse (loading the config reports those).
func TemplateSecretParams(dir, name string) (secret map[string]bool, ok bool) {
	if !templateNameRe.MatchString(name) {
		return nil, false
	}
	var t *template
	var err error
	if dir == "" {
		data, rerr := builtinTemplates.ReadFile("widgets/" + name + ".yaml")
		if rerr != nil {
			return nil, false
		}
		t, err = parseTemplate(data)
	} else {
		t, err = loadTemplate(dir, name)
	}
	if err != nil || t == nil {
		return nil, false
	}
	secret = map[string]bool{}
	for n, p := range t.Params {
		if p.Secret {
			secret[n] = true
		}
	}
	return secret, true
}
