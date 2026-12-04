//go:build gbc

package time

// The process-wide zone table (an rwmutex, which Go source cannot
// declare: docs/design/0042) and the functions that lock it.

type zoneTable struct {
	locs       []locData
	localReady bool
}

var zones = rwmutex(zoneTable{locs: []locData{{name: "UTC", cacheZone: -1}, {name: "Local", cacheZone: -1}}})

// String returns a descriptive name for the time zone information,
// corresponding to the name argument to LoadLocation or FixedZone.
func (l Location) String() string {
	if l.id == 0 {
		return "UTC"
	}
	if l.id == 1 {
		initLocal()
	}
	g := zones.RLock()
	return clone(g.locs[l.id].name)
}

// initLocal loads Local's zone once.
func initLocal() {
	{
		g := zones.RLock()
		if g.localReady {
			return
		}
	}
	d := loadLocal()
	g := zones.Lock()
	if !g.localReady {
		g.locs[1] = d
		g.localReady = true
	}
}

// lookup returns the zone in use in l at sec (seconds since the Unix
// epoch), and its abbreviation when wantName is set.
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
	g := zones.RLock()
	return lookupIn(&g.locs[l.id], sec, wantName)
}

// lookupName returns the offset of the zone with the given abbreviation
// (such as "EST") in l at the given pseudo-Unix time (what the given time
// of day would be in UTC).
func (l Location) lookupName(name ref[string], unix int64) (int, bool) {
	if l.id == 0 {
		return 0, false
	}
	if l.id == 1 {
		initLocal()
	}
	g := zones.RLock()
	d := &g.locs[l.id]
	// First try for a zone with the right name that was actually in
	// effect at the given time. (In Sydney, Australia, both standard and
	// daylight-savings time are abbreviated "EST". Using the offset helps
	// us pick the right one for the given time. It's not perfect: during
	// the backward transition we might pick either one.)
	for i := range d.zone {
		if d.zone[i].name == *name {
			z, nam := lookupIn(d, unix-int64(d.zone[i].offset), true)
			if nam == d.zone[i].name {
				return z.offset, true
			}
		}
	}
	// Otherwise fall back to an ordinary name match.
	for i := range d.zone {
		if d.zone[i].name == *name {
			return d.zone[i].offset, true
		}
	}
	return 0, false
}

// FixedZone returns a Location that always uses the given zone name and
// offset (seconds east of UTC).
func FixedZone(name ref[string], offset int) Location {
	{
		g := zones.RLock()
		if id := findFixed(&g.locs, name, offset); id >= 0 {
			return Location{id: int32(id)}
		}
	}
	g := zones.Lock()
	if id := findFixed(&g.locs, name, offset); id >= 0 {
		return Location{id: int32(id)}
	}
	g.locs = append(g.locs, locData{
		name:       clone(*name),
		zone:       []zone{{clone(*name), offset, false}},
		tx:         []zoneTrans{{alpha, 0}},
		fixed:      true,
		cacheStart: alpha,
		cacheEnd:   omega,
	})
	return Location{id: int32(len(g.locs) - 1)}
}

func findFixed(locs ref[[]locData], name ref[string], offset int) int {
	for i := 2; i < len(*locs); i++ {
		d := &(*locs)[i]
		if d.fixed && d.name == *name && d.zone[0].offset == offset {
			return i
		}
	}
	return -1
}

// intern adds a loaded zone to the table (or finds the one loaded before
// under the same name) and returns its handle.
func intern(d locData) Location {
	{
		g := zones.RLock()
		if id := findLoaded(&g.locs, &d.name); id >= 0 {
			return Location{id: int32(id)}
		}
	}
	g := zones.Lock()
	if id := findLoaded(&g.locs, &d.name); id >= 0 {
		return Location{id: int32(id)}
	}
	g.locs = append(g.locs, d)
	return Location{id: int32(len(g.locs) - 1)}
}

func findLoaded(locs ref[[]locData], name ref[string]) int {
	for i := 2; i < len(*locs); i++ {
		d := &(*locs)[i]
		if !d.fixed && d.name == *name {
			return i
		}
	}
	return -1
}
