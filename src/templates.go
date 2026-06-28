package main

import (
	"context"
	_ "embed"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"
)

//go:embed template.html
var listingTemplate string

//go:embed error.html
var errorTemplate string

func exportTemplates(ctx context.Context, cmd *cli.Command) error {
	dir := cmd.Args().First()
	if dir == "" {
		dir = "."
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	for name, content := range map[string]string{
		"template.html": listingTemplate,
		"error.html":    errorTemplate,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", path, err)
		}
		fmt.Printf("Exported %s\n", path)
	}
	return nil
}

var tpl *template.Template
var errTpl *template.Template

var templateFuncs = template.FuncMap{
	"fmtInt": formatInt,
}

// dev mode template paths relative to the executable
var devTemplatePaths = map[string]string{
	"listing": "../src/template.html",
	"error":   "../src/error.html",
}

// user overrides set via CLI flags
var templateOverrides = map[string]string{}

func initTemplates(listingPath, errorPath string) error {
	if listingPath != "" {
		templateOverrides["listing"] = listingPath
	}
	if errorPath != "" {
		templateOverrides["error"] = errorPath
	}
	return parseTemplates()
}

// resolveTemplate returns the template source for a given key.
// Priority: user override > dev mode file > embedded.
func resolveTemplate(key, embedded string) string {
	if overridePath, ok := templateOverrides[key]; ok {
		if data, err := os.ReadFile(overridePath); err == nil {
			return string(data)
		}
	}
	if buildMode != "release" {
		if relPath, ok := devTemplatePaths[key]; ok {
			if exe, err := os.Executable(); err == nil {
				if resolved, err := filepath.EvalSymlinks(exe); err == nil {
					absPath := filepath.Join(filepath.Dir(resolved), relPath)
					if data, err := os.ReadFile(absPath); err == nil {
						return string(data)
					}
				}
			}
		}
	}
	return embedded
}

func parseTemplates() error {
	listingSrc := resolveTemplate("listing", listingTemplate)
	errorSrc := resolveTemplate("error", errorTemplate)

	var err error
	tpl, err = template.New("listing").Funcs(templateFuncs).Parse(listingSrc)
	if err != nil {
		return fmt.Errorf("failed to parse listing template: %w", err)
	}

	errTpl, err = template.New("error").Parse(errorSrc)
	if err != nil {
		return fmt.Errorf("failed to parse error template: %w", err)
	}

	return nil
}

// reloadTemplates re-parses templates from disk in dev mode
func reloadTemplates() {
	if buildMode == "release" {
		return
	}
	if err := parseTemplates(); err != nil {
		log.Printf("template reload failed: %v", err)
	}
}

func renderError(writer http.ResponseWriter, code int, message string) {
	reloadTemplates()
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(code)
	errTpl.Execute(writer, errorData{
		Code:    code,
		Status:  http.StatusText(code),
		Message: message,
	})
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
