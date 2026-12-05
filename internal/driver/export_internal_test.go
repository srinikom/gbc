package driver

// SetTestStd installs test library packages next to the embedded ones
// (M67, internalpkg_test.go). Call it from an init function only: the
// loader reads it without synchronization.
func SetTestStd(f func(path string) map[string][]byte) { testStd = f }
