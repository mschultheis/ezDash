package server

import "bytes"

// htmlOpen is the opening tag of web/index.html. The frontend reads
// data-language as the configured UI language; without it the browser
// language decides.
var htmlOpen = []byte(`<html lang="en">`)

// withLanguage marks the SPA page with ezdash.yaml `language:` when it is set.
func (s *Server) withLanguage(page []byte) []byte {
	c, _ := s.cfg.Current()
	if c == nil || c.Settings.Language == "" {
		return page
	}
	l := c.Settings.Language // validated: one of config.UILanguages
	tag := []byte(`<html lang="` + l + `" data-language="` + l + `">`)
	return bytes.Replace(page, htmlOpen, tag, 1)
}
