package main

import (
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"
)

var templateFuncs = template.FuncMap{
	"fmtInt": formatInt,
}

// cached compiled templates, only used in release mode
var templateCache = map[string]*template.Template{}

// user overrides set via CLI flags, keyed by template name
var templateOverrides = map[string]string{}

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

	src, err := resolveTemplateSource(name)
	if err != nil {
		log.Printf("template %q: %v", name, err)
		return template.Must(template.New(name).Parse("template error"))
	}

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

func resolveTemplateSource(name string) (string, error) {
	// user override takes priority
	if overridePath, ok := templateOverrides[name]; ok {
		data, err := os.ReadFile(overridePath)
		if err == nil {
			return string(data), nil
		}
	}

	// read from static FS (dev: disk, release: embedded)
	filename := name + ".tpl.html"
	data, err := fs.ReadFile(staticFs(), filename)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", filename, err)
	}
	return string(data), nil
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

func exportTemplates(ctx context.Context, cmd *cli.Command) error {
	dir := cmd.Args().First()
	if dir == "" {
		dir = "."
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	sfs := staticFs()
	entries, err := fs.ReadDir(sfs, ".")
	if err != nil {
		return fmt.Errorf("failed to read static files: %w", err)
	}

	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".tpl.html") {
			continue
		}
		data, err := fs.ReadFile(sfs, entry.Name())
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", entry.Name(), err)
		}
		outPath := filepath.Join(dir, entry.Name())
		if err := os.WriteFile(outPath, data, 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", outPath, err)
		}
		fmt.Printf("Exported %s\n", outPath)
	}
	return nil
}

func fileIcon(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".svg", ".webp", ".ico", ".bmp":
		return "\U0001F5BC"
	case ".mp4", ".webm", ".avi", ".mov", ".mkv":
		return "\U0001F3AC"
	case ".mp3", ".wav", ".ogg", ".flac", ".aac":
		return "\U0001F3B5"
	case ".zip", ".tar", ".gz", ".bz2", ".xz", ".7z", ".rar":
		return "\U0001F4E6"
	case ".pdf":
		return "\U0001F4D5"
	case ".doc", ".docx", ".odt", ".rtf":
		return "\U0001F4DD"
	case ".xls", ".xlsx", ".csv":
		return "\U0001F4CA"
	case ".go", ".js", ".ts", ".py", ".rs", ".c", ".h", ".cpp", ".java", ".rb", ".sh", ".bash":
		return "\U0001F4DC"
	case ".html", ".css", ".json", ".xml", ".yaml", ".yml", ".toml":
		return "\U0001F4C4"
	case ".md", ".txt", ".log":
		return "\U0001F4C3"
	case ".exe", ".bin", ".app":
		return "\u2699"
	default:
		return "\U0001F4C4"
	}
}
