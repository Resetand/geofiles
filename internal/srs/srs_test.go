package srs

import (
	"bytes"
	"errors"
	"net/netip"
	"os"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/common/srs"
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
	data, err := os.ReadFile(path)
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
		&pb.Domain{Type: pb.Domain_Full, Value: "Quic.CFTunnel.com"},
		&pb.Domain{Type: pb.Domain_RootDomain, Value: "T3.Codes"},
		&pb.Domain{Type: pb.Domain_Plain, Value: "Tunnel"},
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
	if len(rule.DomainSuffix) != 2 || !slices.Contains(rule.DomainSuffix, "t3.codes") || !slices.Contains(rule.DomainSuffix, "flagged.io") {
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

	if !ipDefaults.IPSet.Contains(netip.MustParseAddr("1.2.3.8")) || !ipDefaults.IPSet.Contains(netip.MustParseAddr("2001:db8::1")) || ipDefaults.IPSet.Contains(netip.MustParseAddr("1.2.4.0")) {
		t.Fatalf("unexpected CIDR readback: %v", ipDefaults.IPCIDR)
	}
	for domain, want := range map[string]bool{"t3.codes": true, "x.t3.codes": true, "other-t3.codes": false, "quic.cftunnel.com": true, "x.quic.cftunnel.com": false} {
		if rule.DomainMatcher.Match(domain) != want {
			t.Errorf("domain matcher for %s: want %v", domain, want)
		}
	}
	geo := readback(t, dir+"/geo-t3code.srs")
	if len(geo.Options.Rules) != 2 {
		t.Fatalf("geo OR rules: %d, want 2", len(geo.Options.Rules))
	}
	first, second := geo.Options.Rules[0].DefaultOptions, geo.Options.Rules[1].DefaultOptions
	if first.DomainMatcher == nil || first.IPSet != nil {
		t.Fatal("geo missing site half")
	}
	if second.IPSet == nil || second.DomainMatcher != nil {
		t.Fatal("geo missing ip half")
	}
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
	private := readback(t, dir+"/geoip-private.srs").Options.Rules
	if len(private) != 1 || !slices.Equal(private[0].DefaultOptions.IPCIDR, []string{"10.0.0.0/8"}) {
		t.Fatalf("unexpected private IP set: %v", private)
	}
	if _, err := os.Stat(dir + "/geo-private.srs"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("IP-only category should have no combined file, got %v", err)
	}
	com := readback(t, dir+"/geo-com.srs").Options.Rules
	if len(com) != 2 || !slices.Equal(com[0].DefaultOptions.DomainSuffix, []string{"example.com"}) ||
		!slices.Equal(com[1].DefaultOptions.IPCIDR, []string{"8.8.8.8/32"}) {
		t.Fatalf("unexpected combined rules: %v", com)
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
	t.Run("unsafe category", func(t *testing.T) {
		if err := WriteAll(t.TempDir(), site("../escape", &pb.Domain{Type: pb.Domain_RootDomain, Value: "x.com"}), &pb.GeoIPList{}); err == nil {
			t.Fatal("expected unsafe category error")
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

func TestFullyTaggedCategory(t *testing.T) {
	dir := t.TempDir()
	input := site("TAGGED", &pb.Domain{Type: pb.Domain_RootDomain, Value: "gov", Attribute: []*pb.Domain_Attribute{
		{Key: "CN"}, {Key: "Ads", TypedValue: &pb.Domain_Attribute_IntValue{IntValue: 2}},
	}})
	if err := WriteAll(dir, input, &pb.GeoIPList{}); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "@cn", "@ads"} {
		rule := readback(t, dir+"/geosite-tagged"+suffix+".srs").Options.Rules[0].DefaultOptions
		if !rule.DomainMatcher.Match("gov") || !rule.DomainMatcher.Match("example.gov") || rule.DomainMatcher.Match("examplegov") {
			t.Fatalf("incorrect root matching for %q", suffix)
		}
	}
}
