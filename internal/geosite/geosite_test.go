package geosite_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Resetand/geofiles/internal/geosite"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

func writeRules(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"define", "extend"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for path, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestResolveFinalCategories(t *testing.T) {
	tagged := &pb.Domain{Type: pb.Domain_Full, Value: "foo.org", Attribute: []*pb.Domain_Attribute{
		{Key: "ads", TypedValue: &pb.Domain_Attribute_BoolValue{BoolValue: true}},
	}}
	exact := &pb.Domain{Type: pb.Domain_Full, Value: "foo.org"}
	suffix := &pb.Domain{Type: pb.Domain_RootDomain, Value: "foo.org"}
	extension := &pb.Domain{Type: pb.Domain_Full, Value: "bar.org"}
	base := &pb.GeoSite{CountryCode: "BASE", Domain: []*pb.Domain{tagged, exact}}
	other := &pb.GeoSite{CountryCode: "OTHER", Domain: []*pb.Domain{extension}}
	input := &pb.GeoSiteList{Entry: []*pb.GeoSite{base, other}}
	original := proto.Clone(input)
	resolver, err := geosite.Load(writeRules(t, map[string]string{
		"extend/base": "# additions\nfull:foo.org\nfoo.org\ndomain:foo.org\ninclude:other",
		"define/a":    "include:z\ninclude:base",
		"define/z":    "include:base # merged category",
	}))
	if err != nil {
		t.Fatal(err)
	}
	merged := []*pb.Domain{tagged, exact, suffix, extension}
	want := &pb.GeoSiteList{Entry: []*pb.GeoSite{
		{CountryCode: "BASE", Domain: merged}, other,
		{CountryCode: "A", Domain: merged}, {CountryCode: "Z", Domain: merged},
	}}
	got, err := resolver.Resolve(input)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if !proto.Equal(input, original) {
		t.Fatal("modified upstream")
	}
}

func TestInvalidRules(t *testing.T) {
	input := &pb.GeoSiteList{Entry: []*pb.GeoSite{{CountryCode: "BASE"}}}
	for _, tc := range []struct {
		rules map[string]string
		want  string
	}{
		{map[string]string{"define/base": "example.org"}, "already exists"},
		{map[string]string{"extend/missing": "example.org"}, "missing upstream"},
		{map[string]string{"define/x": "example.org", "extend/x": "example.org"}, "also declared"},
		{map[string]string{"define/Bad_Name": "example.org"}, "Bad_Name"},
		{map[string]string{"define/x": "# comment only"}, "no rules"},
		{map[string]string{"define/x": "# comment\n\ninclude:unknown"}, "x:3: unknown category"},
		{map[string]string{"define/x": "include:y", "define/y": "include:x"}, "x -> y -> x"},
		{map[string]string{"define/x": "regexp:("}, "x:1:"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			r, err := geosite.Load(writeRules(t, tc.rules))
			if err == nil {
				_, err = r.Resolve(input)
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestResolveDomainTypes(t *testing.T) {
	r, err := geosite.Load(writeRules(t, map[string]string{
		"define/demo": "Example.ORG\nkeyword:Tracker\n" + `regexp:(^|\.)example\.net$`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Resolve(&pb.GeoSiteList{})
	if err != nil {
		t.Fatal(err)
	}
	want := &pb.GeoSiteList{Entry: []*pb.GeoSite{{CountryCode: "DEMO", Domain: []*pb.Domain{
		{Type: pb.Domain_RootDomain, Value: "example.org"},
		{Type: pb.Domain_Plain, Value: "tracker"},
		{Type: pb.Domain_Regex, Value: `(^|\.)example\.net$`},
	}}}}
	if !proto.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
