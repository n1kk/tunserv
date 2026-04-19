package main

import (
	"archive/zip"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

//go:embed template.html
var listingTemplate string

//go:embed error.html
var errorTemplate string

var tmpl *template.Template
var errTmpl *template.Template

func initTemplates(listingPath, errorPath string) error {
	var err error
	listingSrc := listingTemplate
	errorSrc := errorTemplate

	if listingPath != "" {
		data, err := os.ReadFile(listingPath)
		if err != nil {
			return fmt.Errorf("failed to read listing template: %w", err)
		}
		listingSrc = string(data)
	}

	if errorPath != "" {
		data, err := os.ReadFile(errorPath)
		if err != nil {
			return fmt.Errorf("failed to read error template: %w", err)
		}
		errorSrc = string(data)
	}

	tmpl, err = template.New("listing").Parse(listingSrc)
	if err != nil {
		return fmt.Errorf("failed to parse listing template: %w", err)
	}

	errTmpl, err = template.New("error").Parse(errorSrc)
	if err != nil {
		return fmt.Errorf("failed to parse error template: %w", err)
	}

	return nil
}

type errorData struct {
	Code    int
	Status  string
	Message string
}

type listingData struct {
	Path       string
	ShowParent bool
	Entries    []entry
}

type entry struct {
	Name    string
	Href    string
	Size    string
	ModTime string
	IsDir   bool
	Icon    string
}

func fileServer(root string, listing bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		urlPath := path.Clean(r.URL.Path)
		if urlPath == "" {
			urlPath = "/"
		}

		fullPath := filepath.Join(root, filepath.FromSlash(urlPath))

		// Prevent path traversal
		if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(root)) {
			renderError(w, http.StatusForbidden, "You don't have permission to access this path.")
			return
		}

		info, err := os.Stat(fullPath)
		if err != nil {
			renderError(w, http.StatusNotFound, "The requested path could not be found.")
			return
		}

		// If it's a file, serve it directly
		if !info.IsDir() {
			if r.URL.Query().Has("dl") {
				w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", info.Name()))
			}
			http.ServeFile(w, r, fullPath)
			return
		}

		// Redirect to trailing slash for directories
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
			return
		}

		// Stream directory as zip archive
		if r.URL.Query().Has("dl") && listing {
			streamZip(w, fullPath, info.Name())
			return
		}

		// Check for index.html
		indexPath := filepath.Join(fullPath, "index.html")
		if _, err := os.Stat(indexPath); err == nil {
			http.ServeFile(w, r, indexPath)
			return
		}

		if !listing {
			renderError(w, http.StatusNotFound, "The requested path could not be found.")
			return
		}

		// Render directory listing
		files, err := os.ReadDir(fullPath)
		if err != nil {
			renderError(w, http.StatusInternalServerError, "Failed to read directory.")
			return
		}

		var entries []entry
		for _, f := range files {
			name := f.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}

			fi, err := f.Info()
			if err != nil {
				continue
			}

			e := entry{
				Name:    name,
				Href:    name,
				ModTime: fi.ModTime().Format(time.DateTime),
				IsDir:   f.IsDir(),
			}

			if f.IsDir() {
				e.Href = name + "/"
				e.Icon = "\U0001F4C1"
				e.Size = "-"
			} else {
				e.Icon = fileIcon(name)
				e.Size = humanSize(fi.Size())
			}

			entries = append(entries, e)
		}

		sort.Slice(entries, func(i, j int) bool {
			if entries[i].IsDir != entries[j].IsDir {
				return entries[i].IsDir
			}
			return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		})

		data := listingData{
			Path:       urlPath,
			ShowParent: urlPath != "/",
			Entries:    entries,
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		tmpl.Execute(w, data)
	})
}

func streamZip(w http.ResponseWriter, dirPath string, name string) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+".zip"))

	zw := zip.NewWriter(w)
	defer zw.Close()

	filepath.Walk(dirPath, func(filePath string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}

		relPath, err := filepath.Rel(dirPath, filePath)
		if err != nil {
			return err
		}

		// Skip hidden files
		if strings.HasPrefix(filepath.Base(relPath), ".") {
			return nil
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.Join(name, relPath)
		header.Method = zip.Store // no compression

		writer, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}

		f, err := os.Open(filePath)
		if err != nil {
			return err
		}
		defer f.Close()

		io.Copy(writer, f)
		return nil
	})
}

func renderError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	errTmpl.Execute(w, errorData{
		Code:    code,
		Status:  http.StatusText(code),
		Message: message,
	})
}

func humanSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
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
