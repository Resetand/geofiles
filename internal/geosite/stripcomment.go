package geosite

import "strings"

// stripComment removes a trailing # comment from a raw rule line.
func stripComment(raw string) string {
	if i := strings.Index(raw, "#"); i >= 0 {
		return raw[:i]
	}
	return raw
}
