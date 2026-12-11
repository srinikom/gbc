package tables

// gopkg.in/yaml.v3's resolve.go shape: init functions fill package-level
// tables, which are read-only afterwards (0055 decision 4). (yaml's
// "t := resolveTable; t[...] = ..." alias is another gap, recorded in
// progress/M98.)

import "strings"

var resolveTable = make([]byte, 256)
var resolveMap = make(map[string]string)

func init() {
	resolveTable[int('+')] = 'S'
	resolveTable[int('-')] = 'S'
	for _, c := range "0123456789" {
		resolveTable[int(c)] = 'D'
	}
	for _, s := range []string{"true", "false"} {
		resolveMap[s] = "!!bool"
	}
}

const longTagPrefix = "tag:yaml.org,2002:"

var longTags = make(map[string]string)
var shortTags = make(map[string]string)

func init() {
	for _, stag := range []string{"!!null", "!!bool", "!!str"} {
		ltag := longTagPrefix + stag[2:]
		longTags[stag] = ltag
		shortTags[ltag] = stag
	}
}

func Kind(s string) byte {
	if s == "" {
		return 0
	}
	return resolveTable[s[0]]
}

func Resolve(s string) string { return resolveMap[s] }

func LongTag(tag string) string {
	if ltag, ok := longTags[tag]; ok {
		return ltag
	}
	return tag
}

func ShortTag(tag string) string {
	if strings.HasPrefix(tag, longTagPrefix) {
		if stag, ok := shortTags[tag]; ok {
			return stag
		}
	}
	return tag
}
