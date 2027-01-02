// Package category defines constraints shared by local rules and imported data.
package category

import (
	"fmt"
	"regexp"
)

var name = regexp.MustCompile(`^[a-z0-9!-]+$`)

func ValidName(s string) bool { return name.MatchString(s) }

func ValidateRegexp(pattern string) error {
	// Bound the source before compiling, including patterns read directly from DAT.
	const maxPatternBytes = 64 << 10
	if len(pattern) > maxPatternBytes {
		return fmt.Errorf("regexp exceeds %d bytes", maxPatternBytes)
	}
	_, err := regexp.Compile(pattern)
	return err
}
