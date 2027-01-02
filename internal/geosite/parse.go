package geosite

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Resetand/geofiles/internal/category"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

var (
	domainLabel  = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	keywordChars = regexp.MustCompile(`^[a-z0-9.-]+$`)
)

func parseLine(text string) (*pb.Domain, string, error) {
	kind, value, explicit := strings.Cut(text, ":")
	if !explicit {
		kind, value = "domain", text
	}
	// V2Fly separates attributes with whitespace. Reject unsupported fields
	// instead of treating them as part of a pattern.
	fields := strings.Fields(value)
	if len(fields) != 1 {
		return nil, "", fmt.Errorf("expected a single value for %q", kind)
	}
	value = fields[0]
	if kind != "regexp" {
		value = strings.ToLower(value)
	}
	var typ pb.Domain_Type
	switch kind {
	case "include":
		if !category.ValidName(value) {
			return nil, "", fmt.Errorf("invalid include target %q", value)
		}
		return nil, value, nil
	case "domain", "full":
		if len(value) > 253 {
			return nil, "", fmt.Errorf("domain too long: %q", value)
		}
		for label := range strings.SplitSeq(value, ".") {
			if !domainLabel.MatchString(label) {
				return nil, "", fmt.Errorf("invalid domain %q", value)
			}
		}
		typ = pb.Domain_RootDomain
		if kind == "full" {
			typ = pb.Domain_Full
		}
	case "keyword":
		if !keywordChars.MatchString(value) {
			return nil, "", fmt.Errorf("invalid keyword %q", value)
		}
		typ = pb.Domain_Plain
	case "regexp":
		if err := category.ValidateRegexp(value); err != nil {
			return nil, "", err
		}
		typ = pb.Domain_Regex
	default:
		return nil, "", fmt.Errorf("unknown directive %q", kind)
	}
	return &pb.Domain{Type: typ, Value: value}, "", nil
}
