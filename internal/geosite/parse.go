package geosite

import (
	"fmt"
	"regexp"
	"strings"

	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

// directive prefixes, v2fly style.
const (
	dirFull    = "full:"
	dirDomain  = "domain:"
	dirKeyword = "keyword:"
	dirRegexp  = "regexp:"
	dirInclude = "include:"
)

// parseLine turns one trimmed text line into either a Domain directive, an
// include target, or nothing (called only with non-empty input). Lines must
// parse in one pass; everything unparsable is an error, never a skip.
func parseLine(text string) (d *pb.Domain, include string, err error) {
	switch {
	case strings.HasPrefix(text, dirInclude):
		value := strings.TrimSpace(strings.TrimPrefix(text, dirInclude))
		if !validName(value) {
			return nil, "", fmt.Errorf("include target %q: want lowercase [a-z0-9!-]+", value)
		}
		return nil, value, nil
	case strings.HasPrefix(text, dirFull):
		value, err := domainValue(strings.TrimPrefix(text, dirFull), false)
		if err != nil {
			return nil, "", fmt.Errorf("full:%w", err)
		}
		return &pb.Domain{Type: pb.Domain_Full, Value: value}, "", nil
	case strings.HasPrefix(text, dirRegexp):
		value := strings.TrimSpace(strings.TrimPrefix(text, dirRegexp))
		if value == "" {
			return nil, "", fmt.Errorf("empty regexp directive")
		}
		if _, cerr := regexp.Compile(value); cerr != nil {
			return nil, "", fmt.Errorf("invalid regexp %q: %v", value, cerr)
		}
		return &pb.Domain{Type: pb.Domain_Regex, Value: value}, "", nil
	case strings.HasPrefix(text, dirKeyword):
		value, err := domainValue(strings.TrimPrefix(text, dirKeyword), false)
		if err != nil {
			return nil, "", fmt.Errorf("keyword:%w", err)
		}
		return &pb.Domain{Type: pb.Domain_Plain, Value: value}, "", nil
	case strings.HasPrefix(text, dirDomain):
		value, err := domainValue(strings.TrimPrefix(text, dirDomain), false)
		if err != nil {
			return nil, "", fmt.Errorf("domain:%w", err)
		}
		return &pb.Domain{Type: pb.Domain_RootDomain, Value: value}, "", nil
	default:
		// bare domain shorthand for domain:
		value, err := domainValue(text, true)
		if err != nil {
			return nil, "", fmt.Errorf("unrecognized directive %q", text)
		}
		return &pb.Domain{Type: pb.Domain_RootDomain, Value: value}, "", nil
	}
}

// domainValue validates a non-regexp domain value; bare rejects values that
// would be ambiguous with directive prefixes.
func domainValue(value string, bare bool) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf(" empty domain value")
	}
	if strings.ContainsAny(value, " \t#") {
		return "", fmt.Errorf(" domain %q contains spaces or comments", value)
	}
	if strings.Contains(value, ":") {
		return "", fmt.Errorf(" domain %q contains ':'", value)
	}
	if bare && !validName(value) {
		return "", fmt.Errorf(" bare domain %q has unsupported characters", value)
	}
	return value, nil
}
