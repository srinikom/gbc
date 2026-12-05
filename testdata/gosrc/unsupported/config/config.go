// Package config is shaped like a dependency: most of it compiles with
// GBC, but Dump, Describe and Same use features GBC rejects (reflect,
// pointer identity) and are marked //gbc:unsupported (M48 T16). The
// program never reaches them, so the build succeeds.
package config

import (
	"reflect"
	"strings"
)

// Entry is one key=value line.
type Entry struct {
	Key, Value string
}

// Config is a parsed configuration.
type Config struct {
	Entries []Entry
}

// Parse reads key=value lines, skipping blank lines and comments.
func Parse(text string) *Config {
	c := &Config{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		c.Entries = append(c.Entries, Entry{Key: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
	}
	return c
}

// Get returns the value of key, or def.
func (c *Config) Get(key, def string) string {
	for _, e := range c.Entries {
		if e.Key == key {
			return e.Value
		}
	}
	return def
}

// Len is the number of entries.
func (c *Config) Len() int { return len(c.Entries) }

// Dump prints any value's type and fields.
//
//gbc:unsupported "uses reflect"
func Dump(v any) string {
	if reflect.DeepEqual(v, nil) { // not in GBC's read-only reflect
		return "<nil>"
	}
	rv := reflect.ValueOf(v)
	var b strings.Builder
	b.WriteString(rv.Type().String())
	if rv.Kind() == reflect.Struct {
		for i := 0; i < rv.NumField(); i++ {
			b.WriteString(" " + rv.Type().Field(i).Name)
		}
	}
	return b.String()
}

// Describe names the configuration's type.
//
//gbc:unsupported "uses reflect"
func (c *Config) Describe() string { return reflect.TypeOf(c).String() }

// Same reports whether a and b are the same entry.
//
//gbc:unsupported "compares pointers"
func Same(a, b *Entry) bool { return a == b }

// debugDump is never called: it still compiles, calling Dump's stub.
func debugDump(c *Config) string { return Dump(c.Entries[0]) + c.Describe() }
