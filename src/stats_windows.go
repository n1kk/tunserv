//go:build windows

package main

import "time"

// Windows: CPU time not implemented, returns zero.
func getProcessCPUTime() time.Duration {
	return 0
}
