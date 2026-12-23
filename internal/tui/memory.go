package tui

import (
	"runtime"
	"runtime/debug"
)

const (
	megabyte            = 1 << 20
	spareForCollection  = 48 * megabyte
	largeDocument       = 2 * megabyte
	calmestCollection   = 400
	thriftiestCollector = 25
)

func keepMemoryLow(sourceSize int) {
	if sourceSize < largeDocument {
		debug.SetGCPercent(calmestCollection)
		return
	}
	debug.SetGCPercent(thriftiestCollector)
}

func releaseSpareMemory() {
	debug.FreeOSMemory()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	live := max(stats.HeapAlloc, megabyte)
	debug.SetGCPercent(int(min(max(spareForCollection*100/live, thriftiestCollector), calmestCollection)))
}
