package tui

import (
	"runtime"
	"runtime/debug"
)

const (
	collectAfterGrowth = 25
	mostProcessors     = 2
)

func useLittleMemory() {
	debug.SetGCPercent(collectAfterGrowth)
	runtime.GOMAXPROCS(min(runtime.GOMAXPROCS(0), mostProcessors))
}

func releaseSpareMemory() { debug.FreeOSMemory() }
