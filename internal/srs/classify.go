package srs

import (
	"fmt"
	"net/netip"
	"strings"

	"github.com/Resetand/geofiles/internal/category"
	"github.com/sagernet/sing-box/option"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

func domainRules(domains []*pb.Domain) (option.DefaultHeadlessRule, map[string]*option.DefaultHeadlessRule, error) {
	var base option.DefaultHeadlessRule
	attrs := map[string]*option.DefaultHeadlessRule{}
	for _, d := range domains {
		if d.Value == "" {
			return base, nil, fmt.Errorf("empty domain rule")
		}
		if d.Type == pb.Domain_Regex {
			if err := category.ValidateRegexp(d.Value); err != nil {
				return base, nil, err
			}
		}
		if err := addDomain(&base, d); err != nil {
			return base, nil, err
		}
		for _, attr := range d.Attribute {
			key := strings.ToLower(attr.Key)
			if !category.ValidName(key) {
				return base, nil, fmt.Errorf("invalid attribute %q", key)
			}
			if attrs[key] == nil {
				attrs[key] = new(option.DefaultHeadlessRule)
			}
			if err := addDomain(attrs[key], d); err != nil {
				return base, nil, err
			}
		}
	}
	return base, attrs, nil
}

func addDomain(r *option.DefaultHeadlessRule, d *pb.Domain) error {
	switch d.Type {
	case pb.Domain_Full:
		r.Domain = append(r.Domain, strings.ToLower(d.Value))
	case pb.Domain_RootDomain:
		r.DomainSuffix = append(r.DomainSuffix, strings.ToLower(d.Value))
	case pb.Domain_Plain:
		r.DomainKeyword = append(r.DomainKeyword, strings.ToLower(d.Value))
	case pb.Domain_Regex:
		r.DomainRegex = append(r.DomainRegex, d.Value)
	default:
		return fmt.Errorf("unknown domain type %d", d.Type)
	}
	return nil
}

func writeIP(dir, name string, ip *pb.GeoIP, site *option.DefaultHeadlessRule) error {
	if ip.InverseMatch || len(ip.Cidr) == 0 {
		return fmt.Errorf("geoip-%s: inverse or empty IP set", name)
	}
	rule := option.DefaultHeadlessRule{IPCIDR: make([]string, 0, len(ip.Cidr))}
	for _, cidr := range ip.Cidr {
		addr, ok := netip.AddrFromSlice(cidr.Ip)
		if !ok || cidr.Prefix > uint32(addr.BitLen()) {
			return fmt.Errorf("geoip-%s: invalid CIDR %x/%d", name, cidr.Ip, cidr.Prefix)
		}
		rule.IPCIDR = append(rule.IPCIDR, netip.PrefixFrom(addr, int(cidr.Prefix)).Masked().String())
	}
	if err := write(dir, "geoip-"+name, rule); err != nil {
		return err
	}
	if site != nil {
		// Separate headless rules keep domain and IP matches independent.
		return write(dir, "geo-"+name, *site, rule)
	}
	return nil
}
