package main

import (
	"html/template"
	"io/fs"
	"log"
	"net/http"
)

var templateFuncs = template.FuncMap{
	"fmtInt": formatInt,
}

// cached compiled templates, only used in release mode
var templateCache = map[string]*template.Template{}

// getTemplate returns a compiled template by name.
// Name corresponds to a file in static/ without the .tpl.html suffix.
// Priority: user override file > static FS (dev: disk, release: embedded).
// In release mode, compiled templates are cached.
func getTemplate(name string) *template.Template {
	if buildMode == "release" {
		if cached, ok := templateCache[name]; ok {
			return cached
		}
	}

	filename := name + ".tpl.html"

	data, err := fs.ReadFile(staticFs(), filename)
	if err != nil {
		log.Printf("template %q: %v", name, err)
		return template.Must(template.New(name).Parse("template error"))
	}

	src := string(data)

	compiled, err := template.New(name).Funcs(templateFuncs).Parse(src)
	if err != nil {
		log.Printf("template %q parse error: %v", name, err)
		return template.Must(template.New(name).Parse("template parse error"))
	}

	if buildMode == "release" {
		templateCache[name] = compiled
	}

	return compiled
}

func renderError(writer http.ResponseWriter, code int, message string) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(code)
	getTemplate("error-page").Execute(writer, errorData{
		Code:    code,
		Status:  http.StatusText(code),
		Message: message,
	})
}


