package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
)

func sizeRoute(root string, cache *dirInfoCache) Middleware {
	return func(writer http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
		dirPath := strings.TrimPrefix(req.URL.Path, "/~size")
		fullPath := filepath.Join(root, filepath.FromSlash(dirPath))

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
		cache.unsubscribe(job)
		if err != nil {
			return
		}

		writer.Header().Set("Content-Type", "application/json")
		json.NewEncoder(writer).Encode(map[string]interface{}{
			"fileCount":   stats.FileCount,
			"totalSize":   stats.TotalSize,
			"size":        humanFileSize(stats.TotalSize),
			"hasSymlinks": stats.HasSymlinks,
		})
	}
}

func memoryStats() string {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return fmt.Sprintf("mem %.1fMB / gr %d", float64(mem.HeapInuse)/1024/1024, runtime.NumGoroutine())
}
