package runtime

// A MemStats records statistics about the memory allocator (Go's
// runtime.MemStats, field for field).
//
// GBC (M81 T5, docs/design/0080-html-template-expvar-suffixarray.md
// decision 4): GBC has no garbage collector and no heap of its own:
// ReadMemStats fills the counters its counting allocator keeps (Mallocs,
// Frees, HeapObjects, TotalAlloc) and leaves every other field zero
// (the allocator does not record the size of a freed block, so Alloc,
// HeapAlloc and Sys are zero too). The counts of goroutines still
// running are added when they exit: a goroutine sees its own
// allocations and those of goroutines that have finished.
type MemStats struct {
	// General statistics.
	Alloc      uint64 // GBC: 0
	TotalAlloc uint64 // bytes allocated (never decreases)
	Sys        uint64 // GBC: 0
	Lookups    uint64 // GBC: 0
	Mallocs    uint64 // heap objects allocated
	Frees      uint64 // heap objects freed

	// Heap memory statistics (GBC: HeapObjects only).
	HeapAlloc    uint64
	HeapSys      uint64
	HeapIdle     uint64
	HeapInuse    uint64
	HeapReleased uint64
	HeapObjects  uint64 // Mallocs - Frees

	// Stack memory statistics (GBC: 0).
	StackInuse uint64
	StackSys   uint64

	// Off-heap memory statistics (GBC: 0).
	MSpanInuse  uint64
	MSpanSys    uint64
	MCacheInuse uint64
	MCacheSys   uint64
	BuckHashSys uint64
	GCSys       uint64
	OtherSys    uint64

	// Garbage collector statistics (GBC: 0, there is no collector).
	NextGC        uint64
	LastGC        uint64
	PauseTotalNs  uint64
	PauseNs       [256]uint64
	PauseEnd      [256]uint64
	NumGC         uint32
	NumForcedGC   uint32
	GCCPUFraction float64
	EnableGC      bool
	DebugGC       bool

	// BySize reports per-size class allocation statistics (GBC: zero;
	// GBC's allocator has no size classes).
	BySize [61]struct {
		Size    uint32
		Mallocs uint64
		Frees   uint64
	}
}

// ReadMemStats populates m with memory allocator statistics (GBC: the
// counters MemStats lists; the others are set to zero).
func ReadMemStats(m *MemStats) {
	*m = MemStats{}
	m.Mallocs = uint64(memAllocs())
	m.Frees = uint64(memFrees())
	m.TotalAlloc = uint64(memBytes())
	if m.Mallocs > m.Frees {
		m.HeapObjects = m.Mallocs - m.Frees
	}
}
