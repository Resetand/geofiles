package geosite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

// writeRules materializes a rules dir from name->content for tests.
func writeRules(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for sub := range map[string]bool{"define": true, "extend": true} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range files {
		sub := "define"
		for _, ext := range []string{"github-copilot", "ru-blocked", "kinopub", "anthropic", "openai", "google-gemini"} {
			if strings.Contains(name, ext) {
				sub = "extend"
			}
		}
		if strings.HasPrefix(name, "extend/") {
			sub = "extend"
			name = strings.TrimPrefix(name, "extend/")
		}
		if strings.HasPrefix(name, "define/") {
			sub = "define"
			name = strings.TrimPrefix(name, "define/")
		}
		path := filepath.Join(dir, sub, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// upstream builds a GeoSiteList from code->directive lines.
func upstream(t *testing.T, sites map[string][]string) *pb.GeoSiteList {
	t.Helper()
	list := &pb.GeoSiteList{}
	for code, lines := range sites {
		site := &pb.GeoSite{CountryCode: code}
		for _, l := range lines {
			value, attr, hasAttr := strings.Cut(l, "|")
			d, _, err := parseLine(value)
			if err != nil {
				t.Fatalf("%s: %v", code, err)
			}
			if hasAttr && attr != "" {
				d.Attribute = []*pb.Domain_Attribute{{Key: attr, TypedValue: &pb.Domain_Attribute_BoolValue{BoolValue: true}}}
			}
			site.Domain = append(site.Domain, d)
		}
		list.Entry = append(list.Entry, site)
	}
	return list
}

func mustResolve(t *testing.T, rules map[string]string, sites map[string][]string) *pb.GeoSiteList {
	t.Helper()
	r, err := Load(writeRules(t, rules))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	out, err := r.Resolve(upstream(t, sites))
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	return out
}

func findSite(t *testing.T, list *pb.GeoSiteList, code string) *pb.GeoSite {
	t.Helper()
	for _, e := range list.Entry {
		if strings.EqualFold(e.CountryCode, code) {
			return e
		}
	}
	t.Fatalf("category %q not found", code)
	return nil
}

func TestResolveDefineAppended(t *testing.T) {
	out := mustResolve(t,
		map[string]string{"t3code": "domain:t3.codes\n"},
		map[string][]string{"com": {"full:example.com"}},
	)
	if got := len(out.Entry); got != 2 {
		t.Fatalf("want 2 entries, got %d", got)
	}
	last := out.Entry[1]
	if last.CountryCode != "T3CODE" {
		t.Fatalf("want T3CODE appended, got %q", last.CountryCode)
	}
	if len(last.Domain) != 1 || last.Domain[0].Value != "t3.codes" || last.Domain[0].Type != pb.Domain_RootDomain {
		t.Fatalf("unexpected domains: %+v", last.Domain)
	}
}

func TestResolveExtendPreservesUpstreamAndAppends(t *testing.T) {
	out := mustResolve(t,
		map[string]string{"github-copilot": "domain:extra.com\n"},
		map[string][]string{"github-copilot": {"full:githubstatus.com"}},
	)
	site := findSite(t, out, "github-copilot")
	if len(site.Domain) != 2 {
		t.Fatalf("want 2 domains, got %d", len(site.Domain))
	}
	if site.Domain[0].Value != "githubstatus.com" {
		t.Fatalf("upstream order not preserved: %+v", site.Domain)
	}
	if site.Domain[1].Value != "extra.com" {
		t.Fatalf("addition missing: %+v", site.Domain)
	}
	// untouched category passes through
	other := mustResolve(t,
		map[string]string{"t3code": "domain:t3.codes\n"},
		map[string][]string{"ru-blocked": {"domain:blocked.ru"}},
	)
	if got, _ := proto.Marshal(findSite(t, other, "ru-blocked")); len(got) == 0 {
		t.Fatal("untouched category lost")
	}
}

func TestResolveIncludeAndAttrs(t *testing.T) {
	out := mustResolve(t,
		map[string]string{
			"stable":         "include:github-copilot\ninclude:anthropic\ndomain:extra.io\n",
			"github-copilot": "domain:githubstatus.com\n",
			"anthropic":      "full:claude.googleapis.com\ndomain:datadog.com",
		},
		map[string][]string{
			"github-copilot": {"full:api.github.com"},
			"anthropic":      {"full:anthropic.com|@attr1", "domain:claude.ai"},
		},
	)
	site := findSite(t, out, "STABLE")
	values := map[string]bool{}
	for _, d := range site.Domain {
		values[d.Value] = true
	}
	for _, want := range []string{"api.github.com", "githubstatus.com", "claude.googleapis.com", "datadog.com", "extra.io"} {
		if !values[want] {
			t.Fatalf("missing %q in merged stable: %v", want, site.Domain)
		}
	}
}

func TestResolveDedupe(t *testing.T) {
	out := mustResolve(t,
		map[string]string{"github-copilot": "domain:dup.com\ndomain:dup.com\ndomain:other.com\n"},
		map[string][]string{"github-copilot": {"domain:dup.com"}},
	)
	site := findSite(t, out, "github-copilot")
	// upstream dup.com + one local dup.com (deduped against upstream) + other.com
	if len(site.Domain) != 2 {
		count := map[string]int{}
		for _, d := range site.Domain {
			count[d.Value]++
			if count[d.Value] > 1 {
				t.Fatalf("domain %q duplicated: %d times", d.Value, count[d.Value])
			}
		}
	}
}

func TestResolveValidationErrors(t *testing.T) {
	cases := map[string]struct {
		rules map[string]string
		sites map[string][]string
	}{
		"define exists upstream": {
			rules: map[string]string{"define/github-copilot": "domain:x.com\n"},
			sites: map[string][]string{"github-copilot": {"domain:y.com"}},
		},
		"extend missing upstream": {
			rules: map[string]string{"extend/newcat": "domain:x.com\n"},
			sites: map[string][]string{"com": {"domain:x.com"}},
		},
		"unknown include": {
			rules: map[string]string{"t3code": "include:nonexistent\n"},
			sites: map[string][]string{"com": {"domain:x.com"}},
		},
		"include cycle": {
			rules: map[string]string{"aaa": "include:bbb\n", "bbb": "include:aaa\n"},
			sites: map[string][]string{"com": {"domain:x.com"}},
		},
		"empty file": {
			rules: map[string]string{"t3code": "# only a comment\n"},
			sites: map[string][]string{"com": {"domain:x.com"}},
		},
		"bad directive": {
			rules: map[string]string{"t3code": "prefix:example.com\n"},
			sites: map[string][]string{"com": {"domain:x.com"}},
		},
		"invalid regexp": {
			rules: map[string]string{"t3code": "regexp:([\n"},
			sites: map[string][]string{"com": {"domain:x.com"}},
		},
		"empty directive value": {
			rules: map[string]string{"t3code": "domain:\n"},
			sites: map[string][]string{"com": {"domain:x.com"}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r, err := Load(writeRules(t, tc.rules))
			if err != nil {
				return // load-time rejection is fine
			}
			if _, err := r.Resolve(upstream(t, tc.sites)); err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}
}

func TestLoadNameChecks(t *testing.T) {
	dir := writeRules(t, map[string]string{"Bad_Name": "domain:x.com"})
	if _, err := Load(dir); err == nil {
		t.Fatal("expected filename error")
	}
	dir = writeRules(t, map[string]string{"dup1": "domain:x.com", "define/dup2": "domain:x.com"})
	_ = dir
}
