package srs

import (
	"fmt"
	"net/netip"
	"strings"

	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

// classifyDomain maps one v2fly Domain onto the matching rule fields:
//
//	Full       -> exact domain match
//	RootDomain -> domain_suffix (subdomains included, no extra dot, no trim)
//	Plain      -> domain keyword
//	Regex      -> domain regexp (value validated as Go regexp, kept as-is)
func classifyDomain(d *pb.Domain, dr *domainRule) error {
	value := d.Value
	if strings.HasSuffix(value, ".") && d.Type != pb.Domain_Regex {
		return fmt.Errorf("trailing dot in domain %q", value)
	}
	switch d.Type {
	case pb.Domain_Full:
		if value == "" {
			return fmt.Errorf("empty Full domain")
		}
		dr.full = append(dr.full, value)
	case pb.Domain_RootDomain:
		if value == "" {
			return fmt.Errorf("empty RootDomain")
		}
		dr.suffix = append(dr.suffix, value)
	case pb.Domain_Plain:
		if value == "" {
			return fmt.Errorf("empty Plain keyword")
		}
		dr.keyword = append(dr.keyword, value)
	case pb.Domain_Regex:
		if value == "" {
			return fmt.Errorf("empty Regex")
		}
		if _, err := compileRegexp(value); err != nil {
			return fmt.Errorf("invalid regexp %q: %v", value, err)
		}
		dr.regex = append(dr.regex, value)
	default:
		return fmt.Errorf("unsupported domain type %d (%q)", d.Type, value)
	}
	return nil
}

// classifyCIDR converts a v2fly CIDR to a netip.Prefix string. The Ip field
// must carry 4 (ipv4) or 16 (ipv6) bytes; the IpAddr textual fallback is not
// accepted because upstream data is expected to be binary-consistent.
func classifyCIDR(c *pb.CIDR) (netip.Prefix, error) {
	ip, ok := netip.AddrFromSlice(c.Ip)
	if !ok {
		return netip.Prefix{}, fmt.Errorf("bad cidr ip bytes (%d bytes)", len(c.Ip))
	}
	ip = ip.Unmap()
	if c.Prefix > uint32(ip.BitLen()) {
		return netip.Prefix{}, fmt.Errorf("prefix %d out of range for %s", c.Prefix, ip)
	}
	return netip.PrefixFrom(ip, int(c.Prefix)).Masked(), nil
}
