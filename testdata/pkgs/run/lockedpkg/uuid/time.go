package uuid

import "sync"

// google/uuid's time.go, reduced: lasttime and clockSeq are written only
// in helpers (getTime, clockSequence, setClockSequence) that run with
// timeMu held.

var (
	timeMu   sync.Mutex
	lasttime uint64
	clockSeq uint16
)

func GetTime() uint64 {
	defer timeMu.Unlock()
	timeMu.Lock()
	return getTime()
}

func getTime() uint64 {
	now := uint64(1000)
	if now <= lasttime {
		now = lasttime + 1
	}
	if clockSeq == 0 {
		setClockSequence(-1)
	}
	lasttime = now
	return now
}

func ClockSequence() int {
	defer timeMu.Unlock()
	timeMu.Lock()
	return clockSequence()
}

func clockSequence() int {
	if clockSeq == 0 {
		setClockSequence(-1)
	}
	return int(clockSeq & 0x3fff)
}

func SetClockSequence(seq int) {
	defer timeMu.Unlock()
	timeMu.Lock()
	setClockSequence(seq)
}

func setClockSequence(seq int) {
	if seq == -1 {
		seq = 0x1234
	}
	old := clockSeq
	clockSeq = uint16(seq&0x3fff) | 0x8000
	if old != clockSeq {
		lasttime = 0
	}
}
