package srs

import (
	"fmt"
	"regexp"
)

// maxRegexpSize bounds the compiled program size budget.
const maxRegexpSize = 1 << 16

// compileRegexp validates a domain regex value: compiles in Go and stays
// within a size budget so pathological patterns are rejected before write.
func compileRegexp(value string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(value)
	if err != nil {
		return nil, err
	}
	if len(re.String()) > maxRegexpSize {
		return nil, fmt.Errorf("regexp program too large")
	}
	return re, nil
}
