package uuid

// lastV7time is declared in another file than timeMu and written in a
// lock region of it.

var lastV7time int64

func GetV7Time() int64 {
	timeMu.Lock()
	defer timeMu.Unlock()
	now := int64(2000)
	if now <= lastV7time {
		now = lastV7time + 1
	}
	lastV7time = now
	return now
}
