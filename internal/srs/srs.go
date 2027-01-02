// Package srs renders geosite/geoip lists as sing-box rule-set (.srs) files.
package srs

import (
	"fmt"
	"os"

	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

// Version is the rule-set format version written into every .srs file.
// Version 1 keeps domain_suffix matching legacy-compatible: a suffix entry
// matches the domain itself and all subdomains, without requiring the
// referenced domain to be a split label at the dot.
const Version = C.RuleSetVersion1

// maxRegexpLen bounds accepted regexp source length.
const maxRegexpLen = 1 << 16

// writeFile renders one rule set to path (create or truncate).
func writeFile(path string, ruleSet option.PlainRuleSet) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer f.Close()
	if err := srs.Write(f, ruleSet, Version); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return f.Close()
}

// domainRule collects domain-class match entries for one rule.
type domainRule struct {
	full    []string // pb.Domain_Full -> exact
	suffix  []string // pb.Domain_RootDomain -> domain_suffix
	keyword []string // pb.Domain_Plain -> domain_keyword
	regex   []string // pb.Domain_Regex -> domain_regex
}

// empty reports whether the rule has no entries at all.
func (r *domainRule) empty() bool {
	return len(r.full) == 0 && len(r.suffix) == 0 && len(r.keyword) == 0 && len(r.regex) == 0
}

// headless renders as a sing-box default rule (no invert, no network items).
func (r *domainRule) headless() option.HeadlessRule {
	return option.HeadlessRule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultHeadlessRule{
			Domain:        r.full,
			DomainSuffix:  r.suffix,
			DomainKeyword: r.keyword,
			DomainRegex:   r.regex,
		},
	}
}

// geoRule collects IP-CIDR entries for one rule.
type geoRule struct {
	cidr []string // netip.Prefix strings; ipv4 and ipv6 mixed
}

// empty reports whether the rule has no CIDRs.
func (r *geoRule) empty() bool {
	return len(r.cidr) == 0
}

// headless renders as a sing-box default rule with ip_cidr items; srs.Write
// compiles them into a netipx.IPSet (v4 and v6 separated internally).
func (r *geoRule) headless() option.HeadlessRule {
	return option.HeadlessRule{
		Type: C.RuleTypeDefault,
		DefaultOptions: option.DefaultHeadlessRule{
			IPCIDR: r.cidr,
		},
	}
}
