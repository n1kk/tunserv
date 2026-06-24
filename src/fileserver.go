package main

import (
	"archive/zip"
	"context"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/rjeczalik/notify"
)

//go:embed template.html
var listingTemplate string

//go:embed error.html
var errorTemplate string

var tmpl *template.Template
var errTmpl *template.Template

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
	if p, ok := templateOverrides[key]; ok {
		if data, err := os.ReadFile(p); err == nil {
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
	tmpl, err = template.New("listing").Funcs(templateFuncs).Parse(listingSrc)
	if err != nil {
		return fmt.Errorf("failed to parse listing template: %w", err)
	}

	errTmpl, err = template.New("error").Parse(errorSrc)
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

type errorData struct {
	Code    int
	Status  string
	Message string
}

type listingData struct {
	Path           string
	ShowParent     bool
	Entries        []entry
	ServerStats    string
	FollowSymlinks bool
}

type entry struct {
	Name      string
	Href      string
	Size      string
	ModTime   string
	IsDir     bool
	Icon      string
	FileCount     int
	HasSize       bool // cached size was available at render time
	IsSymlink     bool
	SymlinkTarget string // display path of symlink target
	HasSymlinks   bool   // folder contains symlinked directories
}

type dirInfoCache struct {
	mu      sync.Mutex
	items   map[string]*dirInfoJob
	sem     chan struct{} // concurrency limiter
	queue   chan *dirInfoJob
	maxConc int
	maxSize int
	fsChan  chan notify.EventInfo
	root    string
}

type dirInfoJob struct {
	path           string
	done           chan struct{}
	stats          dirStats
	err            error
	waiters        atomic.Int32
	started        bool
	lastAccessed   time.Time
	followSymlinks bool
}

func newDirInfoCache(maxConcurrency, maxSize int, root string) *dirInfoCache {
	fsChan := make(chan notify.EventInfo, 100)
	cleanRoot := filepath.Clean(root)

	// recursive watch on entire root
	if err := notify.Watch(cleanRoot+"/...", fsChan, notify.All); err != nil {
		log.Printf("warning: file watcher unavailable: %v", err)
	}

	cache := &dirInfoCache{
		items:   make(map[string]*dirInfoJob),
		sem:     make(chan struct{}, maxConcurrency),
		queue:   make(chan *dirInfoJob, 100),
		maxConc: maxConcurrency,
		maxSize: maxSize,
		fsChan:  fsChan,
		root:    cleanRoot,
	}
	go cache.worker()
	go cache.watchLoop()
	return cache
}

func (cache *dirInfoCache) worker() {
	for job := range cache.queue {
		cache.sem <- struct{}{} // acquire slot
		go func(job *dirInfoJob) {
			defer func() { <-cache.sem }() // release slot
			results, err := dirInfoTree(job.path, cache, job.followSymlinks)
			if err != nil {
				job.err = err
				close(job.done)
				return
			}
			job.stats = results[job.path]
			close(job.done)
			// Pre-populate cache with subdirectory stats
			cache.mu.Lock()
			for dirPath, stats := range results {
				if dirPath == job.path {
					continue
				}
				if existing, ok := cache.items[dirPath]; ok {
					// Don't overwrite in-progress or completed jobs
					select {
					case <-existing.done:
					default:
						continue
					}
				}
				precomputed := &dirInfoJob{
					path:         dirPath,
					done:         make(chan struct{}),
					stats:        stats,
					lastAccessed: time.Now(),
				}
				close(precomputed.done)
				cache.items[dirPath] = precomputed
			}
			cache.mu.Unlock()
		}(job)
	}
}

// subscribe returns a job for the path, starting computation if needed.
// The caller must call unsubscribe when done (e.g. client disconnected).
func (cache *dirInfoCache) subscribe(dirPath string, followSymlinks bool) *dirInfoJob {
	cache.mu.Lock()
	defer cache.mu.Unlock()

	now := time.Now()

	job, ok := cache.items[dirPath]
	if ok {
		// evict stale entry if symlinks mode changed and it matters
		select {
		case <-job.done:
			if job.stats.HasSymlinks && job.followSymlinks != followSymlinks {
				delete(cache.items, dirPath)
				ok = false
			}
		default:
		}
	}
	if ok {
		job.lastAccessed = now
		job.waiters.Add(1)
		return job
	}

	cache.evictLocked()

	job = &dirInfoJob{
		path:           dirPath,
		done:           make(chan struct{}),
		lastAccessed:   now,
		followSymlinks: followSymlinks,
	}
	job.waiters.Add(1)
	cache.items[dirPath] = job
	cache.queue <- job
	return job
}

// evictLocked removes the least-recently-accessed completed entry if at capacity.
// Must be called with cache.mu held.
func (cache *dirInfoCache) evictLocked() {
	if len(cache.items) < cache.maxSize {
		return
	}

	var oldestPath string
	var oldestTime time.Time
	first := true

	for path, job := range cache.items {
		// only evict completed jobs with no active waiters
		select {
		case <-job.done:
		default:
			continue
		}
		if job.waiters.Load() > 0 {
			continue
		}
		if first || job.lastAccessed.Before(oldestTime) {
			oldestPath = path
			oldestTime = job.lastAccessed
			first = false
		}
	}

	if !first {
		delete(cache.items, oldestPath)
	}
}

func (cache *dirInfoCache) unsubscribe(job *dirInfoJob) {
	job.waiters.Add(-1)
}

// watchLoop processes filesystem events and invalidates affected cache entries
func (cache *dirInfoCache) watchLoop() {
	for event := range cache.fsChan {
		cache.invalidatePath(event.Path())
	}
}

// invalidatePath removes cache entries for the changed path and all parent
// directories up to the serving root
func (cache *dirInfoCache) invalidatePath(changedPath string) {
	cache.mu.Lock()
	defer cache.mu.Unlock()

	dir := filepath.Dir(changedPath)
	for {
		cleanDir := filepath.Clean(dir)
		delete(cache.items, cleanDir)
		if cleanDir == cache.root || !strings.HasPrefix(cleanDir, cache.root) {
			break
		}
		dir = filepath.Dir(dir)
	}
}

// peek returns cached stats without blocking or starting computation.
// Returns miss if the cached entry was computed in a different symlinks mode
// and the entry actually contains symlinks.
func (cache *dirInfoCache) peek(dirPath string, followSymlinks bool) (dirStats, bool) {
	cache.mu.Lock()
	defer cache.mu.Unlock()

	job, ok := cache.items[dirPath]
	if !ok {
		return dirStats{}, false
	}
	select {
	case <-job.done:
		if job.err != nil {
			return dirStats{}, false
		}
		if job.stats.HasSymlinks && job.followSymlinks != followSymlinks {
			return dirStats{}, false
		}
		job.lastAccessed = time.Now()
		return job.stats, true
	default:
		return dirStats{}, false
	}
}

// wait blocks until the job is done or the context is cancelled.
func (cache *dirInfoCache) wait(ctx context.Context, job *dirInfoJob) (dirStats, error) {
	select {
	case <-job.done:
		return job.stats, job.err
	case <-ctx.Done():
		return dirStats{}, ctx.Err()
	}
}

// resolveFile finds the first root that contains the given URL path
func resolveFile(roots []string, urlPath string) (fullPath string, info os.FileInfo, root string, err error) {
	for _, root := range roots {
		fullPath = filepath.Join(root, filepath.FromSlash(urlPath))
		if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(root)) {
			continue
		}
		info, err = os.Stat(fullPath)
		if err == nil {
			return fullPath, info, root, nil
		}
	}
	return "", nil, "", os.ErrNotExist
}

func fileServer(roots []string, listing bool) (http.Handler, *dirInfoCache) {
	primaryRoot := roots[0]
	cache := newDirInfoCache(10, 500, primaryRoot)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		urlPath := path.Clean(r.URL.Path)
		if urlPath == "" {
			urlPath = "/"
		}

		fullPath, info, _, err := resolveFile(roots, urlPath)
		if err != nil {
			renderError(w, http.StatusNotFound, "The requested path could not be found.")
			return
		}

		// If it's a file, serve it directly
		if !info.IsDir() {
			if r.URL.Query().Has("dl") {
				w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", info.Name()))
			}
			if strings.HasSuffix(fullPath, ".ts") && !strings.HasSuffix(fullPath, ".d.ts") {
				serveTS(w, r, fullPath, info)
				return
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
			zipPath := fullPath
			if resolved, err := filepath.EvalSymlinks(fullPath); err == nil {
				zipPath = resolved
			}
			streamZip(w, r, zipPath, info.Name(), true, cache)
			return
		}

		// Check for index.html across all roots
		for _, root := range roots {
			indexPath := filepath.Join(root, filepath.FromSlash(urlPath), "index.html")
			if _, err := os.Stat(indexPath); err == nil {
				http.ServeFile(w, r, indexPath)
				return
			}
		}

		if !listing {
			renderError(w, http.StatusNotFound, "The requested path could not be found.")
			return
		}

		// Render directory listing
		followSymlinks := r.URL.Query().Has("symlinks")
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

			isSymlink := fi.Mode()&os.ModeSymlink != 0
			isDir := f.IsDir()
			entryPath := filepath.Join(fullPath, name)

			// always resolve symlinks to determine target type
			if isSymlink {
				if target, err := os.Stat(entryPath); err == nil {
					isDir = target.IsDir()
					fi = target
				}
			}

			e := entry{
				Name:      name,
				Href:      name,
				ModTime:   fi.ModTime().Format(time.DateTime),
				IsDir:     isDir,
				IsSymlink: isSymlink,
			}

			if isSymlink {
				if linkTarget, err := os.Readlink(entryPath); err == nil {
					e.SymlinkTarget = linkTarget
				}
			}

			if isDir {
				e.Href = name + "/"
				e.Icon = "\U0001F4C1"
				e.Size = "-"
				dirFullPath := entryPath
				if isSymlink {
					if resolved, err := filepath.EvalSymlinks(dirFullPath); err == nil {
						dirFullPath = resolved
					}
				}
				if stats, ok := cache.peek(dirFullPath, followSymlinks); ok {
					e.HasSize = true
					e.Size = humanSize(stats.TotalSize)
					e.FileCount = stats.FileCount
					e.HasSymlinks = stats.HasSymlinks
				}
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
			Path:           urlPath,
			ShowParent:     urlPath != "/",
			Entries:        entries,
			ServerStats:    memoryStats(),
			FollowSymlinks: followSymlinks,
		}

		reloadTemplates()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		tmpl.Execute(w, data)
	})
	return handler, cache
}

func streamZip(w http.ResponseWriter, r *http.Request, dirPath string, name string, resumable bool, cache *dirInfoCache) {
	if resumable {
		// Use cache if available, otherwise compute directly
		var stats dirStats
		var err error
		job := cache.subscribe(dirPath, false)
		stats, err = cache.wait(r.Context(), job)
		cache.unsubscribe(job)
		if err != nil {
			renderError(w, http.StatusInternalServerError, "Failed to read directory.")
			return
		}
		etag := stats.ETag()
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("ETag", etag)

		if rangeHeader := r.Header.Get("Range"); rangeHeader != "" {
			ifRange := r.Header.Get("If-Range")
			if ifRange == "" || ifRange == etag {
				offset, err := parseRangeOffset(rangeHeader)
				if err == nil && offset > 0 {
					w.Header().Set("Content-Type", "application/zip")
					w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+".zip"))
					w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-/*", offset))
					w.WriteHeader(http.StatusPartialContent)
					writeZip(&skipWriter{dest: w, remaining: offset}, dirPath, name)
					return
				}
			}
		}
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name+".zip"))
	writeZip(w, dirPath, name)
}

func writeZip(dest io.Writer, dirPath string, name string) {
	zipWriter := zip.NewWriter(dest)
	defer zipWriter.Close()

	filepath.Walk(dirPath, func(filePath string, fileInfo os.FileInfo, err error) error {
		if err != nil || fileInfo.IsDir() {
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

		header, err := zip.FileInfoHeader(fileInfo)
		if err != nil {
			return err
		}
		header.Name = filepath.Join(name, relPath)
		header.Method = zip.Store // no compression

		entry, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		file, err := os.Open(filePath)
		if err != nil {
			return err
		}
		defer file.Close()

		io.Copy(entry, file)
		return nil
	})
}

type dirStats struct {
	FileCount   int
	TotalSize   int64
	LatestMod   time.Time
	HasSymlinks bool // tree contains symlinked directories
}

func (ds dirStats) ETag() string {
	return fmt.Sprintf(`"%d-%x"`, ds.TotalSize, ds.LatestMod.UnixNano())
}

// dirInfo walks a directory tree and collects file count, total size,
// and the most recent modification time
func dirInfo(dirPath string) (dirStats, error) {
	results, err := dirInfoTree(dirPath, nil, false)
	if err != nil {
		return dirStats{}, err
	}
	return results[dirPath], nil
}

// dirInfoTree walks a directory tree and returns stats for the root and
// every subdirectory encountered. One walk computes everything.
// If a cache is provided, subdirectories with cached results are used
// directly and their subtrees are skipped.
func dirInfoTree(rootPath string, cache *dirInfoCache, followSymlinks bool) (map[string]dirStats, error) {
	return dirInfoTreeWalk(rootPath, cache, followSymlinks, make(map[string]bool))
}

func dirInfoTreeWalk(rootPath string, cache *dirInfoCache, followSymlinks bool, visited map[string]bool) (map[string]dirStats, error) {
	// cycle detection for symlinks
	realRoot, err := filepath.EvalSymlinks(rootPath)
	if err != nil {
		realRoot = rootPath
	}
	if visited[realRoot] {
		return make(map[string]dirStats), nil
	}
	visited[realRoot] = true

	results := make(map[string]dirStats)
	dirs := []string{} // all directories found, in walk order

	err = filepath.Walk(rootPath, func(filePath string, fileInfo os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if strings.HasPrefix(filepath.Base(filePath), ".") {
			if fileInfo.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// detect symlinks (Walk uses Lstat, so Mode has symlink bit)
		if fileInfo.Mode()&os.ModeSymlink != 0 {
			target, err := os.Stat(filePath)
			if err != nil {
				return nil
			}
			if target.IsDir() {
				parent := filepath.Dir(filePath)
				stats := results[parent]
				stats.HasSymlinks = true
				results[parent] = stats
				// follow symlinked directories when enabled
				if followSymlinks {
					resolved, err := filepath.EvalSymlinks(filePath)
					if err != nil {
						return nil
					}
					if visited[resolved] {
						return nil
					}
					subResults, err := dirInfoTreeWalk(resolved, cache, true, visited)
					if err != nil {
						return nil
					}
					if rs, ok := subResults[resolved]; ok {
						dirs = append(dirs, filePath)
						results[filePath] = rs
					}
				}
			}
			return nil
		}

		if fileInfo.IsDir() {
			// Check cache for completed subdirectory stats
			if filePath != rootPath && cache != nil {
				cache.mu.Lock()
				job, ok := cache.items[filePath]
				cache.mu.Unlock()
				if ok {
					select {
					case <-job.done:
						if job.err == nil {
							dirs = append(dirs, filePath)
							results[filePath] = job.stats
							return filepath.SkipDir
						}
					default:
					}
				}
			}
			dirs = append(dirs, filePath)
			stats := results[filePath]
			if fileInfo.ModTime().After(stats.LatestMod) {
				stats.LatestMod = fileInfo.ModTime()
			}
			results[filePath] = stats
			return nil
		}
		// Attribute file to its direct parent
		parent := filepath.Dir(filePath)
		stats := results[parent]
		stats.FileCount++
		stats.TotalSize += fileInfo.Size()
		if fileInfo.ModTime().After(stats.LatestMod) {
			stats.LatestMod = fileInfo.ModTime()
		}
		results[parent] = stats
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Bubble up: walk dirs in reverse (deepest first) and add to parent
	for i := len(dirs) - 1; i >= 0; i-- {
		dir := dirs[i]
		if dir == rootPath {
			continue
		}
		parent := filepath.Dir(dir)
		child := results[dir]
		p := results[parent]
		p.FileCount += child.FileCount
		p.TotalSize += child.TotalSize
		if child.LatestMod.After(p.LatestMod) {
			p.LatestMod = child.LatestMod
		}
		if child.HasSymlinks {
			p.HasSymlinks = true
		}
		results[parent] = p
	}

	return results, nil
}

// skipWriter discards the first `skip` bytes, then writes
// the rest to the underlying writer
type skipWriter struct {
	dest      io.Writer
	remaining int64
}

func (sw *skipWriter) Write(data []byte) (int, error) {
	if sw.remaining <= 0 {
		return sw.dest.Write(data)
	}
	total := len(data)
	if int64(total) <= sw.remaining {
		sw.remaining -= int64(total)
		return total, nil
	}
	skipped := sw.remaining
	sw.remaining = 0
	written, err := sw.dest.Write(data[skipped:])
	return int(skipped) + written, err
}

func parseRangeOffset(header string) (int64, error) {
	// Range: bytes=12345-
	if !strings.HasPrefix(header, "bytes=") {
		return 0, fmt.Errorf("invalid range header")
	}
	spec := strings.TrimPrefix(header, "bytes=")
	dash := strings.IndexByte(spec, '-')
	if dash < 1 {
		return 0, fmt.Errorf("invalid range spec")
	}
	return strconv.ParseInt(spec[:dash], 10, 64)
}

func renderError(w http.ResponseWriter, code int, message string) {
	reloadTemplates()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	errTmpl.Execute(w, errorData{
		Code:    code,
		Status:  http.StatusText(code),
		Message: message,
	})
}

func serveTS(w http.ResponseWriter, r *http.Request, filePath string, info os.FileInfo) {
	result := api.Build(api.BuildOptions{
		EntryPoints: []string{filePath},
		Bundle:      true,
		Write:       false,
		Target:      api.ESNext,
		Format:      api.FormatESModule,
		Sourcemap:   api.SourceMapInline,
	})

	if len(result.Errors) > 0 {
		w.Header().Set("Content-Type", "application/javascript")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprintf(w, "// TypeScript build error:\n// %s\n", result.Errors[0].Text)
		return
	}

	if len(result.OutputFiles) == 0 {
		http.Error(w, "no output from build", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/javascript")
	http.ServeContent(w, r, filePath+".js", info.ModTime(), strings.NewReader(string(result.OutputFiles[0].Contents)))
}

func formatInt(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var buf strings.Builder
	remainder := len(s) % 3
	if remainder > 0 {
		buf.WriteString(s[:remainder])
		buf.WriteByte(',')
	}
	for i := remainder; i < len(s); i += 3 {
		if i > remainder {
			buf.WriteByte(',')
		}
		buf.WriteString(s[i : i+3])
	}
	return buf.String()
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
