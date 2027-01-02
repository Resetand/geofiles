package srs

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sagernet/sing-box/option"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

// WriteAll renders the merged lists into dir:
//
//	geosite-<code>.srs          base rule per category (attr-less domains)
//	geosite-<code>@<attr>.srs   one per attribute key among that category's domains
//	geoip-<code>.srs            every GeoIP entry
//	geo-<code>.srs              only when both a base geosite rule and a
//	                            non-empty geoip rule exist for the code:
//	                            OR of domain and ip matching in one rule
//
// Codes and attr keys are lowercased in file names. Every error aborts the
// whole run; callers stage outputs elsewhere.
func WriteAll(dir string, sites *pb.GeoSiteList, ips *pb.GeoIPList) error {
	if sites == nil {
		return fmt.Errorf("nil geosite list")
	}
	if ips == nil {
		return fmt.Errorf("nil geoip list")
	}
	if dir == "" || dir == "." || dir == "/" || strings.Contains(dir, "..") {
		return fmt.Errorf("unsafe srs output dir %q", dir)
	}
	if err := osMkdirAll(dir); err != nil {
		return err
	}

	// index geoip entries by lowercase country code
	geoips := make(map[string]*pb.GeoIP, len(ips.Entry))
	for _, entry := range ips.Entry {
		key := strings.ToLower(entry.CountryCode)
		if !validName(key) {
			return fmt.Errorf("geoip unsafe category name %q", entry.CountryCode)
		}
		if _, dup := geoips[key]; dup {
			return fmt.Errorf("geoip duplicate category %q", key)
		}
		geoips[key] = entry
	}

	// render geosite categories in sorted order for deterministic errors
	sitesByCode := make(map[string]*pb.GeoSite, len(sites.Entry))
	codes := make([]string, 0, len(sites.Entry))
	for _, entry := range sites.Entry {
		code := strings.ToLower(entry.CountryCode)
		if !validName(code) {
			return fmt.Errorf("geosite unsafe category name %q", entry.CountryCode)
		}
		if _, dup := sitesByCode[code]; dup {
			return fmt.Errorf("geosite duplicate category %q", code)
		}
		sitesByCode[code] = entry
		codes = append(codes, code)
	}
	sort.Strings(codes)

	written := map[string]bool{} // guard against file name collisions
	for _, code := range codes {
		site := sitesByCode[code]

		base, attrs, attrOrder, err := splitDomains(site)
		if err != nil {
			return fmt.Errorf("geosite-%s: %w", code, err)
		}
		if base.empty() {
			return fmt.Errorf("geosite-%s: no base domains", code)
		}
		var ipRule *geoRule
		if ipEntry, ok := geoips[code]; ok {
			ipRule, err = buildGeoRule(code, ipEntry)
			if err != nil {
				return err
			}
		}

		if err := writeNew(written, dir, "geosite-"+code+".srs", base.headless()); err != nil {
			return err
		}
		for _, key := range attrOrder {
			if err := writeNew(written, dir, "geosite-"+code+"@"+attrFile(key)+".srs", attrs[key].headless()); err != nil {
				return err
			}
		}

		if ipRule != nil && !ipRule.empty() {
			if err := writeNew(written, dir, "geoip-"+code+".srs", ipRule.headless()); err != nil {
				return err
			}
			// combined geo rule: site OR ip as two rules in one set
			if !base.empty() {
				or := option.PlainRuleSet{Rules: []option.HeadlessRule{
					base.headless(),
					ipRule.headless(),
				}}
				if err := writeRaw(written, dir, "geo-"+code+".srs", or); err != nil {
					return err
				}
			}
		}
	}

	// geoip-only codes (no matching geosite category)
	var ipOnly []string
	for code := range geoips {
		if _, ok := sitesByCode[code]; !ok {
			ipOnly = append(ipOnly, code)
		}
	}
	sort.Strings(ipOnly)
	for _, code := range ipOnly {
		ipRule, err := buildGeoRule(code, geoips[code])
		if err != nil {
			return err
		}
		if ipRule.empty() {
			continue
		}
		if err := writeNew(written, dir, "geoip-"+code+".srs", ipRule.headless()); err != nil {
			return err
		}
	}

	return nil
}

// splitDomains partitions one GeoSite's domains into the base rule and
// per-attribute rules (a domain with several attributes joins each of them).
func splitDomains(site *pb.GeoSite) (*domainRule, map[string]*domainRule, []string, error) {
	base := &domainRule{}
	attrs := map[string]*domainRule{}
	attrOrder := []string{}
	for _, d := range site.Domain {
		// base rule receives every domain, tagged or not
		if err := classifyDomain(d, base); err != nil {
			return nil, nil, nil, err
		}
		for _, a := range d.Attribute {
			key, err := attrKey(a)
			if err != nil {
				return nil, nil, nil, err
			}
			if !validName(key) {
				return nil, nil, nil, fmt.Errorf("unsafe attribute key %q", key)
			}
			ar, ok := attrs[key]
			if !ok {
				ar = &domainRule{}
				attrs[key] = ar
				attrOrder = append(attrOrder, key)
			}
			if err := classifyDomain(d, ar); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	sort.Strings(attrOrder)
	return base, attrs, attrOrder, nil
}

// selectKey renders one attribute as its selector key, used verbatim as the
// suffix of "geosite-<code>@<key>.srs": bool attrs use a.Key as-is ("cn" or
// the literal "!cn" for false), other typed values are unusable as selectors.
// attrKey returns the attribute selector key exactly as stored (a.Key),
// used verbatim as the suffix of "geosite-<code>@<key>.srs"; the literal
// "!cn" key arrives already negated from upstream data. Nil typed value
// keeps the bare key; other typed values are unusable as selectors.
func attrKey(a *pb.Domain_Attribute) (string, error) {
	if a == nil || a.Key == "" {
		return "", fmt.Errorf("empty attribute key")
	}
	if a.TypedValue == nil {
		return a.Key, nil
	}
	switch a.TypedValue.(type) {
	case *pb.Domain_Attribute_BoolValue:
		return a.Key, nil
	default:
		return "", fmt.Errorf("unsupported attribute type for key %q", a.Key)
	}
}

// attrFile lowercases an attr key for file naming, dropping other characters.
func attrFile(key string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '!', r == '-', r == '.':
			return r
		case r >= 'A' && r <= 'Z':
			return r + ('a' - 'A')
		default:
			return -1
		}
	}, key)
}

// buildGeoRule collects CIDRs of one GeoIP, rejecting inverse match.
func buildGeoRule(code string, entry *pb.GeoIP) (*geoRule, error) {
	if entry.InverseMatch {
		return nil, fmt.Errorf("geoip-%s: inverse match not supported", code)
	}
	rule := &geoRule{cidr: make([]string, 0, len(entry.Cidr))}
	for _, c := range entry.Cidr {
		prefix, err := classifyCIDR(c)
		if err != nil {
			return nil, fmt.Errorf("geoip-%s: %w", code, err)
		}
		rule.cidr = append(rule.cidr, prefix.String())
	}
	return rule, nil
}

// writeNew writes one single-rule artifact via writeRaw's duplicate guard.
func writeNew(written map[string]bool, dir, name string, rule option.HeadlessRule) error {
	return writeRaw(written, dir, name, option.PlainRuleSet{Rules: []option.HeadlessRule{rule}})
}

// writeRaw writes an arbitrary PlainRuleSet with the same duplicate guard.
func writeRaw(written map[string]bool, dir, name string, ruleSet option.PlainRuleSet) error {
	if written[name] {
		return fmt.Errorf("duplicate output file %s", name)
	}
	written[name] = true
	return writeFile(dir+"/"+name, ruleSet)
}
