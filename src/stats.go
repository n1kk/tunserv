package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
)

func withSystemRoutes(next http.Handler, root string, cache *dirInfoCache) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/~size/") {
			sizeHandler(writer, req, root, cache)
			return
		}
		next.ServeHTTP(writer, req)
	})
}

func sizeHandler(writer http.ResponseWriter, req *http.Request, root string, cache *dirInfoCache) {
	dirPath := strings.TrimPrefix(req.URL.Path, "/~size")
	fullPath := filepath.Join(root, filepath.FromSlash(dirPath))

	// Prevent path traversal
	if !strings.HasPrefix(filepath.Clean(fullPath), filepath.Clean(root)) {
		http.Error(writer, "forbidden", http.StatusForbidden)
		return
	}

	// resolve symlinks so cache key matches the real path
	if resolved, err := filepath.EvalSymlinks(fullPath); err == nil {
		fullPath = resolved
	}

	followSymlinks := req.URL.Query().Has("symlinks")
	job := cache.subscribe(fullPath, followSymlinks)
	stats, err := cache.wait(req.Context(), job)
	if err != nil {
		cache.unsubscribe(job)
		return
	}
	cache.unsubscribe(job)

	writer.Header().Set("Content-Type", "application/json")
	json.NewEncoder(writer).Encode(map[string]interface{}{
		"fileCount":   stats.FileCount,
		"totalSize":   stats.TotalSize,
		"size":        humanFileSize(stats.TotalSize),
		"hasSymlinks": stats.HasSymlinks,
	})
}

func memoryStats() string {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return fmt.Sprintf("mem %.1fMB / gr %d", float64(mem.HeapInuse)/1024/1024, runtime.NumGoroutine())
}
