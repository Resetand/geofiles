package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Resetand/geofiles/internal/srs"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

type fixture struct {
	root, geositePath, geoipPath, rulesDir string
	rawGeosite, rawGeoip                   []byte
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()

	siteList := &pb.GeoSiteList{Entry: []*pb.GeoSite{
		{CountryCode: "OPENAI", Domain: []*pb.Domain{
			{Type: pb.Domain_RootDomain, Value: "openai.com"},
			{Type: pb.Domain_Full, Value: "ads.openai.com", Attribute: []*pb.Domain_Attribute{
				{Key: "ads", TypedValue: &pb.Domain_Attribute_BoolValue{BoolValue: true}},
			}},
		}},
		{CountryCode: "GOOGLE", Domain: []*pb.Domain{
			{Type: pb.Domain_RootDomain, Value: "google.com"},
			{Type: pb.Domain_Plain, Value: "gstatic"},
		}},
	}}
	ipList := &pb.GeoIPList{Entry: []*pb.GeoIP{
		{CountryCode: "GOOGLE", Cidr: []*pb.CIDR{{Ip: net.ParseIP("8.8.8.0").To4(), Prefix: 24}}},
		{CountryCode: "PRIVATE", Cidr: []*pb.CIDR{{Ip: net.ParseIP("10.0.0.0").To4(), Prefix: 8}}},
	}}

	rawGeosite, err := proto.MarshalOptions{Deterministic: true}.Marshal(siteList)
	if err != nil {
		t.Fatal(err)
	}
	rawGeoip, err := proto.MarshalOptions{Deterministic: true}.Marshal(ipList)
	if err != nil {
		t.Fatal(err)
	}

	geositePath := filepath.Join(root, "inputs", "upstream-site.dat")
	geoipPath := filepath.Join(root, "inputs", "upstream-ip.dat")
	writeBytes(t, geositePath, rawGeosite)
	writeBytes(t, geoipPath, rawGeoip)

	rulesDir := filepath.Join(root, "rules")
	writeBytes(t, filepath.Join(rulesDir, "extend", "openai"), []byte("domain:extra.openai.test\n"))
	writeBytes(t, filepath.Join(rulesDir, "define", "custom-group"), []byte("include:openai\ndomain:custom.example\n"))
	writeBytes(t, filepath.Join(rulesDir, "define", "temp-cat"), []byte("full:temp.example\n"))

	return fixture{root, geositePath, geoipPath, rulesDir, rawGeosite, rawGeoip}
}

func writeBytes(t *testing.T, p string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func snapshotDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := make(map[string][]byte)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = b
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}
	return out
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestBuildReadbackDeterminismAndStaleCleanup(t *testing.T) {
	fx := newFixture(t)
	outDir := filepath.Join(fx.root, "release..1", ".dist")
	cfg := buildConfig{fx.geositePath, fx.geoipPath, fx.rulesDir, outDir}

	var stderr bytes.Buffer
	if err := runCLI([]string{
		"--geosite", fx.geositePath, "--geoip", fx.geoipPath,
		"--rules", fx.rulesDir, "--output", outDir,
	}, &stderr); err != nil {
		t.Fatalf("runCLI: %v (%s)", err, stderr.String())
	}

	first := snapshotDir(t, outDir)
	if !bytes.Equal(first["geoip.dat"], fx.rawGeoip) {
		t.Fatalf("geoip.dat differs from upstream input")
	}

	var merged pb.GeoSiteList
	if err := proto.Unmarshal(first["geosite.dat"], &merged); err != nil {
		t.Fatalf("unmarshal geosite.dat: %v", err)
	}
	codes := map[string]bool{}
	for _, e := range merged.GetEntry() {
		codes[strings.ToUpper(e.GetCountryCode())] = true
	}
	for _, code := range []string{"OPENAI", "GOOGLE", "CUSTOM-GROUP", "TEMP-CAT"} {
		if !codes[code] {
			t.Fatalf("merged geosite.dat missing %q", code)
		}
	}

	for _, rel := range []string{
		"sing-box/geosite-openai.srs",
		"sing-box/geosite-openai@ads.srs",
		"sing-box/geosite-custom-group.srs",
		"sing-box/geosite-custom-group@ads.srs",
		"sing-box/geosite-temp-cat.srs",
		"sing-box/geoip-google.srs",
		"sing-box/geo-google.srs",
	} {
		if len(first[rel]) == 0 {
			t.Fatalf("missing or empty %q", rel)
		}
	}

	var m manifest
	if err := json.Unmarshal(first["manifest.json"], &m); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	wantInputs := map[string]string{"geosite.dat": sha256Hex(fx.rawGeosite), "geoip.dat": sha256Hex(fx.rawGeoip)}
	if m.SrsVersion != int(srs.Version) || !maps.Equal(m.Inputs, wantInputs) {
		t.Fatalf("unexpected manifest header: srs_version=%d inputs=%v", m.SrsVersion, m.Inputs)
	}
	wantFiles := map[string]string{}
	for rel, b := range first {
		if rel != "manifest.json" {
			wantFiles[rel] = sha256Hex(b)
		}
	}
	if !maps.Equal(m.Files, wantFiles) {
		t.Fatalf("manifest files mismatch")
	}

	// Repeat in place and into an existing empty dir must be byte-identical.
	if err := runBuild(cfg); err != nil {
		t.Fatalf("repeat build: %v", err)
	}
	if !maps.EqualFunc(first, snapshotDir(t, outDir), bytes.Equal) {
		t.Fatalf("repeat build not deterministic")
	}
	emptyDir := t.TempDir()
	if err := runBuild(buildConfig{fx.geositePath, fx.geoipPath, fx.rulesDir, emptyDir}); err != nil {
		t.Fatalf("build into empty dir: %v", err)
	}
	if !maps.EqualFunc(first, snapshotDir(t, emptyDir), bytes.Equal) {
		t.Fatalf("build into empty dir not deterministic")
	}

	// Removing a rule category removes its stale .srs on rebuild.
	if err := os.Remove(filepath.Join(fx.rulesDir, "define", "temp-cat")); err != nil {
		t.Fatal(err)
	}
	if err := runBuild(cfg); err != nil {
		t.Fatalf("rebuild after rule removal: %v", err)
	}
	if _, exists := snapshotDir(t, outDir)["sing-box/geosite-temp-cat.srs"]; exists {
		t.Fatalf("stale sing-box/geosite-temp-cat.srs survived rebuild")
	}
}

func TestBuildFailureLeavesExistingOutputIntact(t *testing.T) {
	fx := newFixture(t)
	outDir := filepath.Join(fx.root, "dist")
	if err := runBuild(buildConfig{fx.geositePath, fx.geoipPath, fx.rulesDir, outDir}); err != nil {
		t.Fatal(err)
	}
	baseline := snapshotDir(t, outDir)

	emptyFile := filepath.Join(fx.root, "empty.dat")
	corruptFile := filepath.Join(fx.root, "corrupt.dat")
	zeroEntryFile := filepath.Join(fx.root, "zero.dat")
	writeBytes(t, emptyFile, nil)
	writeBytes(t, corruptFile, []byte("not-protobuf"))
	writeBytes(t, zeroEntryFile, []byte{0x50, 0x01})

	badRules := filepath.Join(fx.root, "bad-rules")
	writeBytes(t, filepath.Join(badRules, "extend", "missing"), []byte("domain:a.test\n"))

	cases := []struct {
		name string
		cfg  buildConfig
	}{
		{"empty geosite", buildConfig{emptyFile, fx.geoipPath, fx.rulesDir, outDir}},
		{"corrupt geosite", buildConfig{corruptFile, fx.geoipPath, fx.rulesDir, outDir}},
		{"zero-entry geosite", buildConfig{zeroEntryFile, fx.geoipPath, fx.rulesDir, outDir}},
		{"empty geoip", buildConfig{fx.geositePath, emptyFile, fx.rulesDir, outDir}},
		{"corrupt geoip", buildConfig{fx.geositePath, corruptFile, fx.rulesDir, outDir}},
		{"zero-entry geoip", buildConfig{fx.geositePath, zeroEntryFile, fx.rulesDir, outDir}},
		{"invalid rules", buildConfig{fx.geositePath, fx.geoipPath, badRules, outDir}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := runBuild(tc.cfg); err == nil {
				t.Fatalf("expected error")
			}
			if !maps.EqualFunc(baseline, snapshotDir(t, outDir), bytes.Equal) {
				t.Fatalf("existing output modified on failure")
			}
		})
	}
}

func TestSwapDirRollback(t *testing.T) {
	fx := newFixture(t)
	outDir := filepath.Join(fx.root, "dist")
	if err := runBuild(buildConfig{fx.geositePath, fx.geoipPath, fx.rulesDir, outDir}); err != nil {
		t.Fatal(err)
	}
	baseline := snapshotDir(t, outDir)

	staging := filepath.Join(fx.root, ".dist.staging-test")
	writeBytes(t, filepath.Join(staging, "geosite.dat"), []byte("new"))
	defer os.RemoveAll(staging)

	calls := 0
	boom := errors.New("rename failed")
	err := swapDir(staging, outDir, func(oldpath, newpath string) error {
		calls++
		if calls == 2 {
			return boom
		}
		return os.Rename(oldpath, newpath)
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if !maps.EqualFunc(baseline, snapshotDir(t, outDir), bytes.Equal) {
		t.Fatalf("rollback did not restore existing output")
	}
}

func TestOutputPathSafety(t *testing.T) {
	fx := newFixture(t)
	seed := func(t *testing.T) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "dist")
		if err := runBuild(buildConfig{fx.geositePath, fx.geoipPath, fx.rulesDir, dir}); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	cases := []struct {
		name  string
		setup func(t *testing.T) string
	}{
		{"non-generated dir", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "user")
			writeBytes(t, filepath.Join(d, "keep.txt"), []byte("keep"))
			return d
		}},
		{"extra unrelated file", func(t *testing.T) string {
			d := seed(t)
			writeBytes(t, filepath.Join(d, "notes.txt"), []byte("keep"))
			return d
		}},
		{"extra subdirectory", func(t *testing.T) string {
			d := seed(t)
			if err := os.Mkdir(filepath.Join(d, "extra"), 0o755); err != nil {
				t.Fatal(err)
			}
			return d
		}},
		{"modified artifact", func(t *testing.T) string {
			d := seed(t)
			writeBytes(t, filepath.Join(d, "geoip.dat"), []byte("tampered"))
			return d
		}},
		{"missing artifact", func(t *testing.T) string {
			d := seed(t)
			if err := os.Remove(filepath.Join(d, "geoip.dat")); err != nil {
				t.Fatal(err)
			}
			return d
		}},
		{"symlink inside output", func(t *testing.T) string {
			d := seed(t)
			target := filepath.Join(t.TempDir(), "outside")
			writeBytes(t, target, []byte("x"))
			if err := os.Symlink(target, filepath.Join(d, "sing-box", "link.srs")); err != nil {
				t.Fatal(err)
			}
			return d
		}},
		{"manifest is symlink", func(t *testing.T) string {
			d := seed(t)
			mp := filepath.Join(d, "manifest.json")
			moved := filepath.Join(t.TempDir(), "manifest.json")
			if err := os.Rename(mp, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(moved, mp); err != nil {
				t.Fatal(err)
			}
			return d
		}},
		{"output is symlink", func(t *testing.T) string {
			link := filepath.Join(t.TempDir(), "dist-link")
			if err := os.Symlink(seed(t), link); err != nil {
				t.Fatal(err)
			}
			return link
		}},
		{"output is symlink with trailing slash", func(t *testing.T) string {
			link := filepath.Join(t.TempDir(), "dist-link")
			if err := os.Symlink(seed(t), link); err != nil {
				t.Fatal(err)
			}
			return link + string(os.PathSeparator)
		}},
		{"output is regular file", func(t *testing.T) string {
			f := filepath.Join(t.TempDir(), "file")
			writeBytes(t, f, []byte("x"))
			return f
		}},
		{"forged manifest", func(t *testing.T) string {
			d := filepath.Join(t.TempDir(), "forged")
			writeBytes(t, filepath.Join(d, "manifest.json"), []byte(`{"inputs":{},"files":{"../x":"`+strings.Repeat("a", 64)+`"},"srs_version":1}`))
			return d
		}},
		{"dot", func(t *testing.T) string { return "." }},
		{"dotdot", func(t *testing.T) string { return ".." }},
		{"root", func(t *testing.T) string { return string(os.PathSeparator) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := tc.setup(t)
			if err := runBuild(buildConfig{fx.geositePath, fx.geoipPath, fx.rulesDir, out}); err == nil {
				t.Fatalf("expected refusal for %q", out)
			}
		})
	}
}

func TestCLIFlags(t *testing.T) {
	var stderr bytes.Buffer
	if err := runCLI([]string{"--help"}, &stderr); err != nil {
		t.Fatalf("--help: %v", err)
	}
	if err := runCLI([]string{"extra-arg"}, &stderr); err == nil {
		t.Fatalf("expected error on positional argument")
	}
}
