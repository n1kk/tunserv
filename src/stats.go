package main

import (
	"encoding/json"
	"net/http"
	"runtime"
	"sync"
	"time"
)

type processStats struct {
	mu         sync.Mutex
	cpuPercent float64
	lastSample time.Time
	lastCPU    time.Duration
}

var stats = &processStats{}

func startStatsSampler() {
	stats.lastSample = time.Now()
	stats.lastCPU = getProcessCPUTime()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			cpuNow := getProcessCPUTime()

			stats.mu.Lock()
			elapsed := now.Sub(stats.lastSample).Seconds()
			cpuUsed := (cpuNow - stats.lastCPU).Seconds()
			if elapsed > 0 {
				stats.cpuPercent = (cpuUsed / elapsed) * 100
			}
			stats.lastSample = now
			stats.lastCPU = cpuNow
			stats.mu.Unlock()
		}
	}()
}

type statsResponse struct {
	HeapMB     float64 `json:"heapMB"`
	SysMB      float64 `json:"sysMB"`
	Goroutines int     `json:"goroutines"`
	CPUPercent float64 `json:"cpuPercent"`
}

func withStats(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/~stats" {
			statsHandler(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func statsHandler(w http.ResponseWriter, r *http.Request) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	stats.mu.Lock()
	cpu := stats.cpuPercent
	stats.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(statsResponse{
		HeapMB:     float64(mem.HeapInuse) / 1024 / 1024,
		SysMB:      float64(mem.Sys) / 1024 / 1024,
		Goroutines: runtime.NumGoroutine(),
		CPUPercent: cpu,
	})
}
