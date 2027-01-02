package geosite

import (
	"testing"

	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

func TestParseDomainRules(t *testing.T) {
	for _, tt := range []struct {
		line, want string
		kind       pb.Domain_Type
	}{
		{"Example.ORG", "example.org", pb.Domain_RootDomain},
		{"domain:gov", "gov", pb.Domain_RootDomain},
		{"full:API.Example.org", "api.example.org", pb.Domain_Full},
		{"keyword:AbC", "abc", pb.Domain_Plain},
		{`regexp:^(?:a|b)\S+$`, `^(?:a|b)\S+$`, pb.Domain_Regex},
	} {
		got, _, err := parseLine(tt.line)
		if err != nil || got == nil || got.Type != tt.kind || got.Value != tt.want {
			t.Errorf("%s: got %v, %v", tt.line, got, err)
		}
	}
	for _, line := range []string{
		"example..org", "-abc.org", "abc-.org", "foo!bar", "domain:example.org/path",
		"domain:", "full:.example.org", "regexp:abc @ads", "include:openai @ads", "foo:example.org",
	} {
		if _, _, err := parseLine(line); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
}
