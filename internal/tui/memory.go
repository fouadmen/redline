package tui

import (
	"runtime"
	"runtime/debug"
)

const (
	megabyte            = 1 << 20
	spareForCollection  = 48 * megabyte
	largeDocument       = 16 * megabyte
	calmestCollection   = 400
	thriftiestCollector = 25
)

func releaseSpareMemory() {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	live := max(stats.HeapAlloc, megabyte)
	debug.SetGCPercent(int(min(max(spareForCollection*100/live, thriftiestCollector), calmestCollection)))
	if live > largeDocument {
		debug.FreeOSMemory()
	}
}
