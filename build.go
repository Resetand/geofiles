package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Resetand/geofiles/internal/geosite"
	"github.com/Resetand/geofiles/internal/srs"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

type buildConfig struct {
	geositePath string
	geoipPath   string
	rulesDir    string
	outputDir   string
}

type manifest struct {
	Inputs     map[string]string `json:"inputs"`
	Files      map[string]string `json:"files"`
	SrsVersion int               `json:"srs_version"`
}

func runBuild(cfg buildConfig) error {
	if cfg.geositePath == "" || cfg.geoipPath == "" || cfg.rulesDir == "" || cfg.outputDir == "" {
		return fmt.Errorf("geosite, geoip, rules, and output paths must be non-empty")
	}
	absOut, err := resolveOutputPath(cfg.outputDir)
	if err != nil {
		return err
	}
	if err := validateExistingOutput(absOut); err != nil {
		return err
	}

	rawGeosite, geositeHash, err := readInput(cfg.geositePath)
	if err != nil {
		return fmt.Errorf("read geosite %s: %w", cfg.geositePath, err)
	}
	var siteList pb.GeoSiteList
	if err := proto.Unmarshal(rawGeosite, &siteList); err != nil {
		return fmt.Errorf("unmarshal geosite %s: %w", cfg.geositePath, err)
	}
	if len(siteList.GetEntry()) == 0 {
		return fmt.Errorf("geosite %s: no entries", cfg.geositePath)
	}

	rawGeoip, geoipHash, err := readInput(cfg.geoipPath)
	if err != nil {
		return fmt.Errorf("read geoip %s: %w", cfg.geoipPath, err)
	}
	var ipList pb.GeoIPList
	if err := proto.Unmarshal(rawGeoip, &ipList); err != nil {
		return fmt.Errorf("unmarshal geoip %s: %w", cfg.geoipPath, err)
	}
	if len(ipList.GetEntry()) == 0 {
		return fmt.Errorf("geoip %s: no entries", cfg.geoipPath)
	}

	resolver, err := geosite.Load(cfg.rulesDir)
	if err != nil {
		return fmt.Errorf("load rules %s: %w", cfg.rulesDir, err)
	}
	merged, err := resolver.Resolve(&siteList)
	if err != nil {
		return fmt.Errorf("resolve geosite rules: %w", err)
	}
	if len(merged.GetEntry()) == 0 {
		return fmt.Errorf("resolved geosite list is empty")
	}
	mergedBytes, err := proto.MarshalOptions{Deterministic: true}.Marshal(merged)
	if err != nil {
		return fmt.Errorf("marshal merged geosite: %w", err)
	}

	parentDir := filepath.Dir(absOut)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(parentDir, "."+filepath.Base(absOut)+".staging-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := os.Chmod(staging, 0o755); err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(staging, "geosite.dat"), mergedBytes, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, "geoip.dat"), rawGeoip, 0o644); err != nil {
		return err
	}
	singboxDir := filepath.Join(staging, "sing-box")
	if err := os.Mkdir(singboxDir, 0o755); err != nil {
		return err
	}
	if err := srs.WriteAll(singboxDir, merged, &ipList); err != nil {
		return fmt.Errorf("write sing-box srs: %w", err)
	}

	files, err := scanArtifacts(staging)
	if err != nil {
		return fmt.Errorf("scan staged artifacts: %w", err)
	}
	manifestBytes, err := json.MarshalIndent(manifest{
		Inputs:     map[string]string{"geosite.dat": geositeHash, "geoip.dat": geoipHash},
		Files:      files,
		SrsVersion: int(srs.Version),
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, "manifest.json"), append(manifestBytes, '\n'), 0o644); err != nil {
		return err
	}

	return swapDir(staging, absOut, os.Rename)
}

func resolveOutputPath(outputDir string) (string, error) {
	clean := filepath.Clean(outputDir)
	if clean == "." || clean == ".." {
		return "", fmt.Errorf("refusing to use %q as output directory", outputDir)
	}
	abs, err := filepath.Abs(clean)
	if err != nil {
		return "", err
	}
	if filepath.Dir(abs) == abs {
		return "", fmt.Errorf("refusing to use filesystem root %q as output directory", abs)
	}
	return abs, nil
}

func readInput(filePath string) ([]byte, string, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, "", err
	}
	if len(raw) == 0 {
		return nil, "", fmt.Errorf("empty file")
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}

func hashFile(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// scanArtifacts walks dir without following symlinks, rejects any unexpected
// or non-regular entry, and returns slash-separated relative paths -> sha256
// for every generated artifact (excluding manifest.json).
func scanArtifacts(dir string) (map[string]string, error) {
	files := make(map[string]string)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symlink %q", rel)
		}
		if d.IsDir() {
			if rel != "sing-box" {
				return fmt.Errorf("unexpected directory %q", rel)
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected non-regular file %q", rel)
		}
		if rel == "manifest.json" {
			return nil
		}
		isAllowed := rel == "geosite.dat" || rel == "geoip.dat" ||
			(path.Dir(rel) == "sing-box" && strings.HasSuffix(rel, ".srs") && len(path.Base(rel)) > len(".srs"))
		if !isAllowed {
			return fmt.Errorf("unexpected file %q", rel)
		}
		sum, err := hashFile(p)
		if err != nil {
			return err
		}
		files[rel] = sum
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func validateExistingOutput(outputDir string) error {
	info, err := os.Lstat(outputDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("refusing to replace non-directory or symlink output %q", outputDir)
	}
	entries, err := os.ReadDir(outputDir)
	if err != nil || len(entries) == 0 {
		return err
	}

	manifestPath := filepath.Join(outputDir, "manifest.json")
	if mi, err := os.Lstat(manifestPath); err != nil || !mi.Mode().IsRegular() {
		return fmt.Errorf("refusing to replace non-generated output %q: missing regular manifest.json", outputDir)
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Files) == 0 || m.SrsVersion <= 0 {
		return fmt.Errorf("refusing to replace output %q: invalid manifest.json", outputDir)
	}
	actual, err := scanArtifacts(outputDir)
	if err != nil {
		return fmt.Errorf("refusing to replace output %q: %w", outputDir, err)
	}
	if !maps.Equal(actual, m.Files) {
		return fmt.Errorf("refusing to replace output %q: files do not match manifest.json", outputDir)
	}
	return nil
}

func swapDir(staging, outputDir string, rename func(oldpath, newpath string) error) error {
	if _, err := os.Lstat(outputDir); os.IsNotExist(err) {
		return rename(staging, outputDir)
	} else if err != nil {
		return err
	}
	if err := validateExistingOutput(outputDir); err != nil {
		return err
	}

	base := filepath.Base(outputDir)
	backupDir, err := os.MkdirTemp(filepath.Dir(outputDir), "."+base+".backup-*")
	if err != nil {
		return err
	}
	backupTarget := filepath.Join(backupDir, base)
	if err := rename(outputDir, backupTarget); err != nil {
		_ = os.RemoveAll(backupDir)
		return fmt.Errorf("backup existing output: %w", err)
	}
	if err := rename(staging, outputDir); err != nil {
		if rbErr := rename(backupTarget, outputDir); rbErr != nil {
			return fmt.Errorf("publish output: %w (rollback failed: %v; backup at %s)", err, rbErr, backupTarget)
		}
		_ = os.RemoveAll(backupDir)
		return fmt.Errorf("publish output: %w", err)
	}
	return os.RemoveAll(backupDir)
}
