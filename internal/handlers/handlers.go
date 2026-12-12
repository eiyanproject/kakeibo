package handlers

import (
	"encoding/json"
	"html/template"

	"kakeibo/internal/config"
	"kakeibo/internal/repo"
)

type Handlers struct {
	Store *repo.Store
	Cfg   config.Config
}

// toJS embeds a value in a <script> block. json.Marshal escapes <, > and &
// (as \u003c and so on), so the output cannot close the script element.
func toJS(v any) template.JS {
	b, _ := json.Marshal(v)
	return template.JS(b) // nosemgrep: go.lang.security.audit.xss.template-html-does-not-escape.unsafe-template-type
}
