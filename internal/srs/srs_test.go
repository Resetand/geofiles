package srs

import (
	"bytes"
	"net/netip"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

// site builds a GeoSite with full/root/keyword/regex entries.
func site(code string, domains ...*pb.Domain) *pb.GeoSiteList {
	return &pb.GeoSiteList{Entry: []*pb.GeoSite{{CountryCode: code, Domain: domains}}}
}

// ipList builds a GeoIPList from prefix strings.
func ipList(code string, prefixes ...string) *pb.GeoIPList {
	entry := &pb.GeoIP{CountryCode: code}
	for _, p := range prefixes {
		prefix := netip.MustParsePrefix(p)
		ip := prefix.Addr().AsSlice()
		entry.Cidr = append(entry.Cidr, &pb.CIDR{Ip: ip, Prefix: uint32(prefix.Bits())})
	}
	return &pb.GeoIPList{Entry: []*pb.GeoIP{entry}}
}

func readback(t *testing.T, path string) option.PlainRuleSetCompat {
	t.Helper()
	data, err := readFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	rules, err := srs.Read(bytes.NewReader(data), true)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if rules.Version != Version {
		t.Fatalf("version %d, want %d", rules.Version, Version)
	}
	return rules
}

func TestWriteAllGeositeAndReadback(t *testing.T) {
	dir := t.TempDir()
	list := site("T3CODE",
		&pb.Domain{Type: pb.Domain_Full, Value: "quic.cftunnel.com"},
		&pb.Domain{Type: pb.Domain_RootDomain, Value: "t3.codes"},
		&pb.Domain{Type: pb.Domain_Plain, Value: "tunnel"},
		&pb.Domain{Type: pb.Domain_Regex, Value: `(^|\.)axiom\.co$`},
		&pb.Domain{Type: pb.Domain_RootDomain, Value: "flagged.io", Attribute: []*pb.Domain_Attribute{
			{Key: "!cn", TypedValue: &pb.Domain_Attribute_BoolValue{BoolValue: false}},
		}},
	)
	ips := ipList("T3CODE", "1.2.3.0/24", "2001:db8::/32")

	if err := WriteAll(dir, list, ips); err != nil {
		t.Fatalf("writeall: %v", err)
	}

	base := readback(t, dir+"/geosite-t3code.srs")
	if len(base.Options.Rules) != 1 {
		t.Fatalf("want 1 rule, got %d", len(base.Options.Rules))
	}
	rule := base.Options.Rules[0].DefaultOptions
	if len(rule.Domain) != 1 || rule.Domain[0] != "quic.cftunnel.com" {
		t.Fatalf("full: %v", rule.Domain)
	}
	if len(rule.DomainSuffix) != 2 || !contains(rule.DomainSuffix, "t3.codes", "flagged.io") {
		t.Fatalf("suffix, want t3.codes+flagged.io, got: %v", rule.DomainSuffix)
	}
	if len(rule.DomainKeyword) != 1 || rule.DomainKeyword[0] != "tunnel" {
		t.Fatalf("keyword: %v", rule.DomainKeyword)
	}
	if len(rule.DomainRegex) != 1 {
		t.Fatalf("regex: %v", rule.DomainRegex)
	}

	// literal !cn key used as-is
	attr := readback(t, dir+"/geosite-t3code@!cn.srs")
	if len(attr.Options.Rules) != 1 {
		t.Fatalf("attr rules: %d", len(attr.Options.Rules))
	}
	arule := attr.Options.Rules[0].DefaultOptions
	if len(arule.DomainSuffix) != 1 || arule.DomainSuffix[0] != "flagged.io" {
		t.Fatalf("!cn suffix: %v", arule.DomainSuffix)
	}

	// geoip file with both families
	ipRule := readback(t, dir+"/geoip-t3code.srs")
	ipDefaults := ipRule.Options.Rules[0].DefaultOptions
	if len(ipDefaults.IPCIDR) == 0 {
		t.Fatal("ip set empty after readback")
	}
	found4, found6 := false, false
	for _, cidr := range ipDefaults.IPCIDR {
		if strings.HasPrefix(cidr, "1.2.3.") {
			found4 = true
		}
		if strings.Contains(cidr, "2001:db8") {
			found6 = true
		}
	}
	if !found4 || !found6 {
		t.Fatalf("cidr readback missing families: %v", ipDefaults.IPCIDR)
	}

	// combined geo rule: one default rule ORing site and ip
	geo := readback(t, dir+"/geo-t3code.srs")
	if len(geo.Options.Rules) != 2 {
		t.Fatalf("geo OR rules: %d, want 2", len(geo.Options.Rules))
	}
	first, second := geo.Options.Rules[0].DefaultOptions, geo.Options.Rules[1].DefaultOptions
	if len(first.DomainSuffix) == 0 && len(second.DomainSuffix) == 0 {
		t.Fatal("geo missing site half")
	}
	if len(first.IPCIDR) == 0 && len(second.IPCIDR) == 0 {
		t.Fatal("geo missing ip half")
	}
}

func contains(list []string, want ...string) bool {
	set := map[string]bool{}
	for _, v := range list {
		set[v] = true
	}
	for _, w := range want {
		if !set[w] {
			return false
		}
	}
	return true
}

func TestWriteAllGeoipOnlyCode(t *testing.T) {
	dir := t.TempDir()
	sites := site("COM", &pb.Domain{Type: pb.Domain_RootDomain, Value: "example.com"})
	ips := &pb.GeoIPList{Entry: []*pb.GeoIP{
		{CountryCode: "COM", Cidr: []*pb.CIDR{{Ip: netip.MustParseAddr("8.8.8.8").AsSlice(), Prefix: 32}}},
		{CountryCode: "PRIVATE", Cidr: []*pb.CIDR{{Ip: netip.MustParseAddr("10.0.0.0").AsSlice(), Prefix: 8}}},
	}}
	if err := WriteAll(dir, sites, ips); err != nil {
		t.Fatalf("writeall: %v", err)
	}
	if _, err := readFile(dir + "/geoip-private.srs"); err != nil {
		t.Fatalf("geoip-private missing: %v", err)
	}
	if _, err := readFile(dir + "/geo-com.srs"); err != nil {
		t.Fatalf("geo-com expected when both halves exist: %v", err)
	}
}

func TestWriteAllRejectsBadInput(t *testing.T) {
	t.Run("inverse match", func(t *testing.T) {
		dir := t.TempDir()
		ips := &pb.GeoIPList{Entry: []*pb.GeoIP{{CountryCode: "X", InverseMatch: true}}}
		if err := WriteAll(dir, site("X", &pb.Domain{Type: pb.Domain_RootDomain, Value: "x.com"}), ips); err == nil {
			t.Fatal("expected inverse match error")
		}
	})
	t.Run("empty site", func(t *testing.T) {
		dir := t.TempDir()
		sites := &pb.GeoSiteList{Entry: []*pb.GeoSite{{CountryCode: "EMPTY"}}}
		if err := WriteAll(dir, sites, &pb.GeoIPList{}); err == nil {
			t.Fatal("expected empty site error")
		}
	})
	t.Run("unsafe dir", func(t *testing.T) {
		if err := WriteAll("../escape", site("X", &pb.Domain{Type: pb.Domain_RootDomain, Value: "x.com"}), &pb.GeoIPList{}); err == nil {
			t.Fatal("expected unsafe dir error")
		}
	})
	t.Run("bad cidr", func(t *testing.T) {
		dir := t.TempDir()
		ips := &pb.GeoIPList{Entry: []*pb.GeoIP{{CountryCode: "X", Cidr: []*pb.CIDR{{Ip: []byte{1, 2, 3}, Prefix: 8}}}}}
		if err := WriteAll(dir, site("X", &pb.Domain{Type: pb.Domain_RootDomain, Value: "x.com"}), ips); err == nil {
			t.Fatal("expected bad cidr error")
		}
	})
}

func TestVersionConstant(t *testing.T) {
	if Version != C.RuleSetVersion1 {
		t.Fatalf("version %d != RuleSetVersion1", Version)
	}
}

// readFile wraps os.ReadFile for tests.
func readFile(path string) ([]byte, error) {
	return osReadFile(path)
}
