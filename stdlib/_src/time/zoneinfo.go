// Time zones (docs/design/0035-time-timers-context.md decision 2), ported
// from Go's time/zoneinfo.go, zoneinfo_read.go and zoneinfo_unix.go
// (Copyright 2009-2011 The Go Authors, BSD-style license).
//
// A Location is a Copy handle to an immutable zone kept in a process-wide
// table that is never shrunk (Go's Locations are effectively immortal
// too). LoadLocation and FixedZone return the existing entry for a name
// (and offset) loaded before, so the table holds each zone once. Index 0
// is UTC (the zero Location, Go's nil *Location), index 1 Local, loaded
// on first use from $TZ or /etc/localtime.

package time

import "errors"

// Externs (runtime/gbc_std.h): file access for the zoneinfo database.
// Results >= 0, or -errno.

func zoneOpen(path ref[string]) int
func zoneRead(fd int, p mutview[byte]) int
func zoneClose(fd int) int
func zoneGetenv(key ref[string]) string
func zoneHasenv(key ref[string]) bool

// A Location maps time instants to the zone in use at that time. The
// zero Location is UTC.
type Location struct {
	id int32
}

// UTC represents Universal Coordinated Time (UTC).
var UTC = Location{id: 0}

// Local represents the system's local time zone: $TZ if set ("" means
// UTC, "foo" the zoneinfo file foo, "/path" a file), else /etc/localtime.
var Local = Location{id: 1}

// A zone represents a single time zone such as CET.
type zone struct {
	name   string // abbreviated name, "CET"
	offset int    // seconds east of UTC
	isDST  bool   // is this zone Daylight Savings Time?
}

// A zoneTrans represents a single time zone transition.
type zoneTrans struct {
	when  int64 // transition time, in seconds since 1970 GMT
	index uint8 // the index of the zone that goes into effect at that time
}

// alpha and omega are the beginning and end of time for zone transitions.
const (
	alpha = -1 << 63
	omega = 1<<63 - 1
)

type locData struct {
	name   string
	zone   []zone
	tx     []zoneTrans
	extend string
	fixed  bool // from FixedZone (looked up by name and offset)

	// Most lookups are for times near the time the location was loaded:
	// the zone in effect then, valid for cacheStart <= sec < cacheEnd
	// (Go's one-element cache; cacheZone -1: none).
	cacheStart int64
	cacheEnd   int64
	cacheZone  int
}

type zoneTable struct {
	locs       []locData
	localReady bool
}

var zones = rwmutex(zoneTable{locs: []locData{{name: "UTC", cacheZone: -1}, {name: "Local", cacheZone: -1}}})

// zoneInfo is the result of a lookup.
type zoneInfo struct {
	offset int
	start  int64
	end    int64
	isDST  bool
}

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

// loadLocal is Go's initLocal for Unix.
func loadLocal() locData {
	tzKey := "TZ"
	if !zoneHasenv(&tzKey) {
		if d, err := loadLocation(&"localtime", &"/etc"); err == nil {
			d.name = "Local"
			return d
		}
	} else if tz := zoneGetenv(&tzKey); tz != "" {
		if tz[0] == ':' {
			tz = tz[1:]
		}
		if tz != "" && tz[0] == '/' {
			if d, err := loadLocation(&tz, &""); err == nil {
				if tz == "/etc/localtime" {
					d.name = "Local"
				} else {
					d.name = clone(tz)
				}
				return d
			}
		} else if tz != "" && tz != "UTC" {
			if d, err := loadPlatform(&tz); err == nil {
				return d
			}
		}
	}
	return locData{name: "UTC", cacheZone: -1}
}

// lookupIn returns the zone in use at the instant sec (seconds since the
// Unix epoch) in d, and its abbreviation when wantName is set.
func lookupIn(d ref[locData], sec int64, wantName bool) (zoneInfo, string) {
	if len(d.zone) == 0 {
		if wantName {
			return zoneInfo{start: alpha, end: omega}, "UTC"
		}
		return zoneInfo{start: alpha, end: omega}, ""
	}
	zi := 0
	r := zoneInfo{}
	if c := d.cacheZone; c >= 0 && d.cacheStart <= sec && sec < d.cacheEnd {
		r = zoneInfo{offset: d.zone[c].offset, start: d.cacheStart, end: d.cacheEnd, isDST: d.zone[c].isDST}
		if wantName {
			return r, clone(d.zone[c].name)
		}
		return r, ""
	}
	if len(d.tx) == 0 || sec < d.tx[0].when {
		zi = lookupFirstZone(d)
		end := int64(omega)
		if len(d.tx) > 0 {
			end = d.tx[0].when
		}
		r = zoneInfo{offset: d.zone[zi].offset, start: alpha, end: end, isDST: d.zone[zi].isDST}
	} else {
		// Binary search for entry with largest time <= sec.
		end := int64(omega)
		lo := 0
		hi := len(d.tx)
		for hi-lo > 1 {
			m := int(uint(lo+hi) >> 1)
			lim := d.tx[m].when
			if sec < lim {
				end = lim
				hi = m
			} else {
				lo = m
			}
		}
		zi = int(d.tx[lo].index)
		r = zoneInfo{offset: d.zone[zi].offset, start: d.tx[lo].when, end: end, isDST: d.zone[zi].isDST}
		// If we're at the end of the known zone transitions, try the
		// extend string.
		if lo == len(d.tx)-1 && d.extend != "" {
			if e, name, ok := tzset(&d.extend, r.start, sec); ok {
				if wantName {
					return e, name
				}
				return e, ""
			}
		}
	}
	if wantName {
		return r, clone(d.zone[zi].name)
	}
	return r, ""
}

// lookupFirstZone returns the index of the time zone to use for times
// before the first transition time, or when there are no transition
// times (Go's algorithm, from tzcode's localtime.c).
func lookupFirstZone(d ref[locData]) int {
	// Case 1.
	if !firstZoneUsed(d) {
		return 0
	}
	// Case 2.
	if len(d.tx) > 0 && d.zone[d.tx[0].index].isDST {
		for zi := int(d.tx[0].index) - 1; zi >= 0; zi-- {
			if !d.zone[zi].isDST {
				return zi
			}
		}
	}
	// Case 3.
	for zi := range d.zone {
		if !d.zone[zi].isDST {
			return zi
		}
	}
	// Case 4.
	return 0
}

func firstZoneUsed(d ref[locData]) bool {
	for i := range d.tx {
		if d.tx[i].index == 0 {
			return true
		}
	}
	return false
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

// offset returns the offset of the zone in use in l at sec.
func (l Location) offset(sec int64) int {
	if l.id == 0 {
		return 0
	}
	z, _ := l.lookup(sec, false)
	return z.offset
}

// A tzsetSpec is a parsed tzset string.
type tzsetSpec struct {
	stdName, dstName     string
	stdOffset, dstOffset int
	hasDST               bool
	startRule, endRule   rule
}

// tzsetParse parses a TZ string like the one found in the TZ environment
// variable (Go's tzset, without the lookup).
func tzsetParse(s ref[string]) (tzsetSpec, bool) {
	var r tzsetSpec
	i, ok := 0, false
	r.stdName, i, ok = tzsetName(s, i)
	if ok {
		r.stdOffset, i, ok = tzsetOffset(s, i)
	}
	if !ok {
		return tzsetSpec{}, false
	}
	// The numbers in the tzset string are added to local time to get
	// UTC, but our offsets are added to UTC to get local time, so we
	// negate the number we see here.
	r.stdOffset = -r.stdOffset
	if i == len(*s) || (*s)[i] == ',' {
		// No daylight savings time.
		return r, true
	}
	r.hasDST = true
	r.dstName, i, ok = tzsetName(s, i)
	if ok {
		if i == len(*s) || (*s)[i] == ',' {
			r.dstOffset = r.stdOffset + secondsPerHour
		} else {
			r.dstOffset, i, ok = tzsetOffset(s, i)
			r.dstOffset = -r.dstOffset // as with stdOffset, above
		}
	}
	if !ok {
		return tzsetSpec{}, false
	}
	rules := ",M3.2.0,M11.1.0" // default DST rules per tzcode
	rs := &rules
	j := 0
	if i < len(*s) {
		rs = s
		j = i
	}
	// The TZ definition does not mention ';' here but tzcode accepts it.
	if (*rs)[j] != ',' && (*rs)[j] != ';' {
		return tzsetSpec{}, false
	}
	j++
	r.startRule, j, ok = tzsetRule(rs, j)
	if !ok || j == len(*rs) || (*rs)[j] != ',' {
		return tzsetSpec{}, false
	}
	j++
	r.endRule, j, ok = tzsetRule(rs, j)
	if !ok || j < len(*rs) {
		return tzsetSpec{}, false
	}
	return r, true
}

// tzset takes a timezone string like the one found in the TZ environment
// variable, the time of the last time zone transition expressed as
// seconds since January 1, 1970 00:00:00 UTC, and a time expressed the
// same way, and returns the zone in use and its abbreviation.
func tzset(s ref[string], lastTxSec, sec int64) (zoneInfo, string, bool) {
	r, ok := tzsetParse(s)
	if !ok {
		return zoneInfo{}, "", false
	}
	if !r.hasDST {
		return zoneInfo{offset: r.stdOffset, start: lastTxSec, end: omega}, r.stdName, true
	}
	stdOffset, dstOffset := r.stdOffset, r.dstOffset
	stdName, dstName := r.stdName, r.dstName

	// Compute start of year in seconds since Unix epoch, and seconds
	// since then to get to sec.
	year, yday := absSeconds(sec + unixToInternal + internalToAbsolute).days().yearYday()
	ysec := int64((yday-1)*secondsPerDay) + sec%secondsPerDay
	ystart := sec - ysec

	startSec := int64(tzruleTime(year, r.startRule, stdOffset))
	endSec := int64(tzruleTime(year, r.endRule, dstOffset))
	dstIsDST, stdIsDST := true, false
	// Note: this is a flipping of "DST" and "STD" while retaining the
	// labels. This happens in southern hemispheres.
	if endSec < startSec {
		startSec, endSec = endSec, startSec
		stdName, dstName = dstName, stdName
		stdOffset, dstOffset = dstOffset, stdOffset
		stdIsDST, dstIsDST = dstIsDST, stdIsDST
	}

	// The start and end values that we return are accurate close to a
	// daylight savings transition, but are otherwise just the start and
	// end of the year.
	if ysec < startSec {
		return zoneInfo{offset: stdOffset, start: ystart, end: startSec + ystart, isDST: stdIsDST}, stdName, true
	} else if ysec >= endSec {
		return zoneInfo{offset: stdOffset, start: endSec + ystart, end: ystart + 365*secondsPerDay, isDST: stdIsDST}, stdName, true
	}
	return zoneInfo{offset: dstOffset, start: startSec + ystart, end: endSec + ystart, isDST: dstIsDST}, dstName, true
}

// tzsetName returns the timezone name at s[i:], the index after it, and
// reports whether the parsing is OK.
func tzsetName(s ref[string], i int) (string, int, bool) {
	if i >= len(*s) {
		return "", 0, false
	}
	if (*s)[i] != '<' {
		for j := i; j < len(*s); j++ {
			switch (*s)[j] {
			case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', ',', '-', '+':
				if j-i < 3 {
					return "", 0, false
				}
				return (*s)[i:j], j, true
			}
		}
		if len(*s)-i < 3 {
			return "", 0, false
		}
		return (*s)[i:], len(*s), true
	}
	for j := i; j < len(*s); j++ {
		if (*s)[j] == '>' {
			return (*s)[i+1 : j], j + 1, true
		}
	}
	return "", 0, false
}

// tzsetOffset returns the timezone offset at s[i:] in seconds, the index
// after it, and reports whether the parsing is OK.
func tzsetOffset(s ref[string], i int) (int, int, bool) {
	if i >= len(*s) {
		return 0, 0, false
	}
	neg := false
	if (*s)[i] == '+' {
		i++
	} else if (*s)[i] == '-' {
		i++
		neg = true
	}
	// The tzdata code permits values up to 24 * 7 here, although POSIX
	// does not.
	hours, i, ok := tzsetNum(s, i, 0, 24*7)
	if !ok {
		return 0, 0, false
	}
	off := hours * secondsPerHour
	if i == len(*s) || (*s)[i] != ':' {
		if neg {
			off = -off
		}
		return off, i, true
	}
	mins := 0
	mins, i, ok = tzsetNum(s, i+1, 0, 59)
	if !ok {
		return 0, 0, false
	}
	off += mins * secondsPerMinute
	if i == len(*s) || (*s)[i] != ':' {
		if neg {
			off = -off
		}
		return off, i, true
	}
	secs := 0
	secs, i, ok = tzsetNum(s, i+1, 0, 59)
	if !ok {
		return 0, 0, false
	}
	off += secs
	if neg {
		off = -off
	}
	return off, i, true
}

// ruleKind is the kinds of rules that can be seen in a tzset string.
type ruleKind int

const (
	ruleJulian ruleKind = iota
	ruleDOY
	ruleMonthWeekDay
)

// rule is a rule read from a tzset string.
type rule struct {
	kind ruleKind
	day  int
	week int
	mon  int
	time int // transition time
}

// tzsetRule parses a rule from s[i:]; it returns the rule and the index
// after it, and reports success.
func tzsetRule(s ref[string], i int) (rule, int, bool) {
	var r rule
	if i >= len(*s) {
		return rule{}, 0, false
	}
	ok := false
	if (*s)[i] == 'J' {
		jday := 0
		jday, i, ok = tzsetNum(s, i+1, 1, 365)
		if !ok {
			return rule{}, 0, false
		}
		r.kind = ruleJulian
		r.day = jday
	} else if (*s)[i] == 'M' {
		mon := 0
		mon, i, ok = tzsetNum(s, i+1, 1, 12)
		if !ok || i == len(*s) || (*s)[i] != '.' {
			return rule{}, 0, false
		}
		week := 0
		week, i, ok = tzsetNum(s, i+1, 1, 5)
		if !ok || i == len(*s) || (*s)[i] != '.' {
			return rule{}, 0, false
		}
		day := 0
		day, i, ok = tzsetNum(s, i+1, 0, 6)
		if !ok {
			return rule{}, 0, false
		}
		r.kind = ruleMonthWeekDay
		r.day = day
		r.week = week
		r.mon = mon
	} else {
		day := 0
		day, i, ok = tzsetNum(s, i, 0, 365)
		if !ok {
			return rule{}, 0, false
		}
		r.kind = ruleDOY
		r.day = day
	}
	if i == len(*s) || (*s)[i] != '/' {
		r.time = 2 * secondsPerHour // 2am is the default
		return r, i, true
	}
	offset, j, ok2 := tzsetOffset(s, i+1)
	if !ok2 {
		return rule{}, 0, false
	}
	r.time = offset
	return r, j, true
}

// tzsetNum parses a number at s[i:]; it returns the number and the index
// after it, and reports success. The number must be between min and max.
func tzsetNum(s ref[string], i int, min, max int) (int, int, bool) {
	if i >= len(*s) {
		return 0, 0, false
	}
	num := 0
	for j := i; j < len(*s); j++ {
		c := (*s)[j]
		if c < '0' || c > '9' {
			if j == i || num < min {
				return 0, 0, false
			}
			return num, j, true
		}
		num = num*10 + int(c) - '0'
		if num > max {
			return 0, 0, false
		}
	}
	if num < min {
		return 0, 0, false
	}
	return num, len(*s), true
}

// tzruleTime takes a year, a rule, and a timezone offset, and returns the
// number of seconds since the start of the year that the rule takes
// effect.
func tzruleTime(year int, r rule, off int) int {
	s := 0
	switch r.kind {
	case ruleJulian:
		s = (r.day - 1) * secondsPerDay
		if isLeap(year) && r.day >= 60 {
			s += secondsPerDay
		}
	case ruleDOY:
		s = r.day * secondsPerDay
	case ruleMonthWeekDay:
		// Zeller's Congruence.
		m1 := (r.mon+9)%12 + 1
		yy0 := year
		if r.mon <= 2 {
			yy0--
		}
		yy1 := yy0 / 100
		yy2 := yy0 % 100
		dow := ((26*m1-2)/10 + 1 + yy2 + yy2/4 + yy1/4 - 2*yy1) % 7
		if dow < 0 {
			dow += 7
		}
		// Now dow is the day-of-week of the first day of r.mon. Get the
		// day-of-month of the first "dow" day.
		d := r.day - dow
		if d < 0 {
			d += 7
		}
		for i := 1; i < r.week; i++ {
			if d+7 >= daysIn(Month(r.mon), year) {
				break
			}
			d += 7
		}
		d += daysBefore(Month(r.mon))
		if isLeap(year) && r.mon > 2 {
			d++
		}
		s = d * secondsPerDay
	}
	return s + r.time - off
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

var errLocation = errors.New("time: invalid location name")

var errBadData = errors.New("malformed time zone information")

// LoadLocation returns the Location with the given name.
//
// If the name is "" or "UTC", LoadLocation returns UTC. If the name is
// "Local", LoadLocation returns Local. Otherwise, the name is taken to be
// a location name corresponding to a file in the IANA Time Zone database,
// such as "America/New_York", looked for in the directory named by the
// ZONEINFO environment variable, then in the system's standard
// locations. (Go also reads zip files and its own copy of the database;
// GBC does not.)
func LoadLocation(name ref[string]) (Location, error) {
	if *name == "" || *name == "UTC" {
		return UTC, nil
	}
	if *name == "Local" {
		return Local, nil
	}
	if containsDotDot(name) || (*name)[0] == '/' || (*name)[0] == '\\' {
		// No valid IANA Time Zone name contains a single dot, much less
		// dot dot. Likewise, none begin with a slash.
		return UTC, errLocation
	}
	var firstErr error
	zKey := "ZONEINFO"
	if dir := zoneGetenv(&zKey); dir != "" {
		path := dir + "/" + *name
		data, errno := readZoneFile(&path)
		if errno == 0 {
			d, err := parseTZData(name, &data)
			if err == nil {
				return intern(d), nil
			}
			firstErr = err
		} else if errno != eNOENT {
			firstErr = errnoError(errno)
		}
	}
	d, err := loadPlatform(name)
	if err == nil {
		return intern(d), nil
	}
	if firstErr == nil {
		firstErr = err
	}
	return UTC, firstErr
}

// LoadLocationFromTZData returns a Location with the given name
// initialized from the IANA Time Zone database-formatted data.
func LoadLocationFromTZData(name ref[string], data view[byte]) (Location, error) {
	d, err := parseTZData(name, data)
	if err != nil {
		return UTC, err
	}
	return intern(d), nil
}

// containsDotDot reports whether s contains "..".
func containsDotDot(s ref[string]) bool {
	for i := 0; i+1 < len(*s); i++ {
		if (*s)[i] == '.' && (*s)[i+1] == '.' {
			return true
		}
	}
	return false
}

// loadPlatform loads name from the system's zoneinfo directories.
func loadPlatform(name ref[string]) (locData, error) {
	var firstErr error
	dirs := [...]string{"/usr/share/zoneinfo/", "/usr/share/lib/zoneinfo/", "/usr/lib/locale/TZ/", "/etc/zoneinfo"}
	for i := range dirs {
		d, err := loadLocation(name, &dirs[i])
		if err == nil {
			return d, nil
		}
		if firstErr == nil && !isNotFound(&err) {
			firstErr = err
		}
	}
	if firstErr != nil {
		return locData{}, firstErr
	}
	return locData{}, errors.New("unknown time zone " + *name)
}

// notFound is loadLocation's error for a missing file.
var notFound = errors.New("no such file or directory")

func isNotFound(err ref[error]) bool { return errors.Is(err, &notFound) }

// loadLocation reads name from the directory dir ("" for a path).
func loadLocation(name ref[string], dir ref[string]) (locData, error) {
	path := clone(*name)
	if *dir != "" {
		path = *dir + "/" + *name
	}
	data, errno := readZoneFile(&path)
	if errno != 0 {
		if errno == eNOENT {
			return locData{}, notFound
		}
		return locData{}, errnoError(errno)
	}
	return parseTZData(name, &data)
}

const (
	eNOENT      = 2
	maxFileSize = 10 << 20
)

// readZoneFile reads a whole file; errno is 0 on success.
func readZoneFile(path ref[string]) ([]byte, int) {
	fd := zoneOpen(path)
	if fd < 0 {
		return nil, -fd
	}
	var buf [4096]byte
	var ret []byte
	for {
		n := zoneRead(fd, mut(buf[:]))
		if n < 0 {
			zoneClose(fd)
			return nil, -n
		}
		if n == 0 {
			break
		}
		ret = append(ret, buf[:n]...)
		if len(ret) > maxFileSize {
			zoneClose(fd)
			return nil, 27 // EFBIG
		}
	}
	zoneClose(fd)
	return ret, 0
}

// errnoError is the error Go's syscall.Errno prints for the errors
// reading a zone file can give.
func errnoError(errno int) error {
	switch errno {
	case 13:
		return errors.New("permission denied")
	case 20:
		return errors.New("not a directory")
	case 21:
		return errors.New("is a directory")
	case 27:
		return errors.New("file too large")
	case 36:
		return errors.New("file name too long")
	case 40:
		return errors.New("too many levels of symbolic links")
	}
	var buf [20]byte
	n := fmtInt(mut(buf[:]), len(buf), uint64(errno))
	return errors.New("errno " + string(buf[n:]))
}

func big4(p view[byte], off int) uint32 {
	return uint32(p[off+3]) | uint32(p[off+2])<<8 | uint32(p[off+1])<<16 | uint32(p[off])<<24
}

// byteString makes a string of p, stopping at the first NUL.
func byteString(p view[byte]) string {
	for i := range p {
		if p[i] == 0 {
			return string(p[:i])
		}
	}
	return string(p)
}

// parseTZData parses the IANA Time Zone database format (tzfile(5)),
// versions 1-3, as Go's LoadLocationFromTZData does.
func parseTZData(name ref[string], data view[byte]) (locData, error) {
	// 4-byte magic "TZif"
	if len(data) < 4 || string(data[:4]) != "TZif" {
		return locData{}, errBadData
	}
	off := 4
	// 1-byte version, then 15 bytes of padding
	if len(data)-off < 16 {
		return locData{}, errBadData
	}
	version := 0
	switch data[off] {
	case 0:
		version = 1
	case '2':
		version = 2
	case '3':
		version = 3
	default:
		return locData{}, errBadData
	}
	off += 16

	// six big-endian 32-bit integers: number of UTC/local indicators,
	// standard/wall indicators, leap seconds, transition times, local
	// time zones, characters of time zone abbrev strings
	const (
		nUTCLocal = iota
		nStdWall
		nLeap
		nTime
		nZone
		nChar
	)
	var n [6]int
	if len(data)-off < 24 {
		return locData{}, errBadData
	}
	for i := 0; i < 6; i++ {
		n[i] = int(big4(data, off))
		off += 4
	}

	// If we have version 2 or 3, then the data is first written out in a
	// 32-bit format, then written out again in a 64-bit format. Skip the
	// 32-bit format and read the 64-bit one, as it can describe a broader
	// range of dates.
	is64 := false
	if version > 1 {
		skip := n[nTime]*4 + n[nTime] + n[nZone]*6 + n[nChar] + n[nLeap]*8 + n[nStdWall] + n[nUTCLocal]
		// Skip the version 2 header that we just read.
		skip += 4 + 16
		if len(data)-off < skip+24 {
			return locData{}, errBadData
		}
		off += skip
		is64 = true
		// Read the counts again, they can differ.
		for i := 0; i < 6; i++ {
			n[i] = int(big4(data, off))
			off += 4
		}
	}

	size := 4
	if is64 {
		size = 8
	}
	txtimes := off
	txzones := txtimes + n[nTime]*size
	zonedata := txzones + n[nTime]
	abbrev := zonedata + n[nZone]*6
	leaps := abbrev + n[nChar]
	isstd := leaps + n[nLeap]*(size+4)
	isutc := isstd + n[nStdWall]
	end := isutc + n[nUTCLocal]
	if end > len(data) {
		return locData{}, errBadData // ran out of data
	}

	extend := ""
	if rest := data[end:]; len(rest) > 2 && rest[0] == '\n' && rest[len(rest)-1] == '\n' {
		extend = string(rest[1 : len(rest)-1])
	}

	// Now we can build up a useful data structure. First the zone
	// information: utcoff[4] isdst[1] nameindex[1]
	nzone := n[nZone]
	if nzone == 0 {
		// Reject tzdata files with no zones. There's nothing useful in
		// them.
		return locData{}, errBadData
	}
	zs := make([]zone, 0, nzone)
	for i := 0; i < nzone; i++ {
		p := zonedata + 6*i
		b := int(data[p+5])
		if b >= n[nChar] {
			return locData{}, errBadData
		}
		zs = append(zs, zone{
			name:   byteString(data[abbrev+b : abbrev+n[nChar]]),
			offset: int(int32(big4(data, p))),
			isDST:  data[p+4] != 0,
		})
	}

	// Now the transition time info.
	tx := make([]zoneTrans, 0, n[nTime]+1)
	for i := 0; i < n[nTime]; i++ {
		when := int64(0)
		if !is64 {
			when = int64(int32(big4(data, txtimes+4*i)))
		} else {
			when = int64(uint64(big4(data, txtimes+8*i))<<32 | uint64(big4(data, txtimes+8*i+4)))
		}
		zi := data[txzones+i]
		if int(zi) >= nzone {
			return locData{}, errBadData
		}
		tx = append(tx, zoneTrans{when: when, index: zi})
	}
	if len(tx) == 0 {
		// Build fake transition to cover all time. This happens in fixed
		// locations like "Etc/GMT0".
		tx = append(tx, zoneTrans{when: alpha, index: 0})
	}
	d := locData{name: clone(*name), zone: zs, tx: tx, extend: extend, cacheZone: -1}
	// Fill in the cache with information about right now, since that
	// will be the most common lookup (a zone from the extend string is
	// cached only when it is one of the file's zones).
	sec := wallNow() / 1e9
	for i := range d.tx {
		if d.tx[i].when <= sec && (i+1 == len(d.tx) || sec < d.tx[i+1].when) {
			if i+1 < len(d.tx) {
				d.cacheStart = d.tx[i].when
				d.cacheEnd = d.tx[i+1].when
				d.cacheZone = int(d.tx[i].index)
			} else if d.extend != "" {
				if z, zname, ok := tzset(&d.extend, d.tx[i].when, sec); ok {
					if zi := findZone(&d.zone, &zname, z.offset, z.isDST); zi >= 0 {
						d.cacheStart = z.start
						d.cacheEnd = z.end
						d.cacheZone = zi
					}
				}
			} else {
				d.cacheStart = d.tx[i].when
				d.cacheEnd = omega
				d.cacheZone = int(d.tx[i].index)
			}
			break
		}
	}
	return d, nil
}

func findZone(zones ref[[]zone], name ref[string], offset int, isDST bool) int {
	for i := range *zones {
		z := &(*zones)[i]
		if z.name == *name && z.offset == offset && z.isDST == isDST {
			return i
		}
	}
	return -1
}
