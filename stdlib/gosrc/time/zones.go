//go:build !gbc

package time

import "sync"

// Go version of zones_gbc.go, which GBC compiles instead (Go source
// cannot declare the table's rwmutex: docs/design/0042); it only lets go
// vet check the package.

type zoneTable struct {
	mu         sync.RWMutex
	locs       []locData
	localReady bool
}

var zones = &zoneTable{locs: []locData{{name: "UTC", cacheZone: -1}, {name: "Local", cacheZone: -1}}}

func (l Location) String() string {
	if l.id == 0 {
		return "UTC"
	}
	if l.id == 1 {
		initLocal()
	}
	zones.mu.RLock()
	defer zones.mu.RUnlock()
	return zones.locs[l.id].name
}

func initLocal() {
	zones.mu.RLock()
	ready := zones.localReady
	zones.mu.RUnlock()
	if ready {
		return
	}
	d := loadLocal()
	zones.mu.Lock()
	defer zones.mu.Unlock()
	if !zones.localReady {
		zones.locs[1] = d
		zones.localReady = true
	}
}

func (l Location) lookup(sec int64, wantName bool) (zoneInfo, string) {
	if l.id == 0 {
		if wantName {
			return zoneInfo{start: alpha, end: omega}, "UTC"
		}
		return zoneInfo{start: alpha, end: omega}, ""
	}
	if l.id == 1 {
		initLocal()
	}
	zones.mu.RLock()
	defer zones.mu.RUnlock()
	return lookupIn(&zones.locs[l.id], sec, wantName)
}

//gbc:param name=ref
func (l Location) lookupName(name string, unix int64) (int, bool) {
	if l.id == 0 {
		return 0, false
	}
	if l.id == 1 {
		initLocal()
	}
	zones.mu.RLock()
	defer zones.mu.RUnlock()
	d := &zones.locs[l.id]
	for i := range d.zone {
		if d.zone[i].name == name {
			z, nam := lookupIn(d, unix-int64(d.zone[i].offset), true)
			if nam == d.zone[i].name {
				return z.offset, true
			}
		}
	}
	for i := range d.zone {
		if d.zone[i].name == name {
			return d.zone[i].offset, true
		}
	}
	return 0, false
}

//gbc:param name=ref
func FixedZone(name string, offset int) Location {
	zones.mu.Lock()
	defer zones.mu.Unlock()
	for i := 2; i < len(zones.locs); i++ {
		d := &zones.locs[i]
		if d.fixed && d.name == name && d.zone[0].offset == offset {
			return Location{id: int32(i)}
		}
	}
	zones.locs = append(zones.locs, locData{
		name:       name,
		zone:       []zone{{name, offset, false}},
		tx:         []zoneTrans{{alpha, 0}},
		fixed:      true,
		cacheStart: alpha,
		cacheEnd:   omega,
	})
	return Location{id: int32(len(zones.locs) - 1)}
}

func intern(d locData) Location {
	zones.mu.Lock()
	defer zones.mu.Unlock()
	for i := 2; i < len(zones.locs); i++ {
		if !zones.locs[i].fixed && zones.locs[i].name == d.name {
			return Location{id: int32(i)}
		}
	}
	zones.locs = append(zones.locs, d)
	return Location{id: int32(len(zones.locs) - 1)}
}
