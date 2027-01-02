// Package geosite resolves local category definitions against an upstream DAT.
package geosite

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Resetand/geofiles/internal/category"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

type ruleFile struct {
	path   string
	extend bool
	lines  []rule
}

type rule struct {
	line    int
	domain  *pb.Domain
	include string
}

type Resolver struct {
	files map[string]*ruleFile
}

func Load(dir string) (*Resolver, error) {
	r := &Resolver{files: make(map[string]*ruleFile)}
	for _, mode := range []string{"define", "extend"} {
		base := filepath.Join(dir, mode)
		entries, err := os.ReadDir(base)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name := e.Name()
			path := filepath.Join(base, name)
			if !e.Type().IsRegular() || !category.ValidName(name) {
				return nil, fmt.Errorf("%s: expected a lowercase category file", path)
			}
			if other := r.files[name]; other != nil {
				return nil, fmt.Errorf("%s: category also declared in %s", path, other.path)
			}
			f := &ruleFile{path: path, extend: mode == "extend"}
			if err := f.read(); err != nil {
				return nil, err
			}
			r.files[name] = f
		}
	}
	if len(r.files) == 0 {
		return nil, fmt.Errorf("%s: no local rules", dir)
	}
	return r, nil
}

func (rf *ruleFile) read() error {
	f, err := os.Open(rf.path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line, _, _ := strings.Cut(sc.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		d, inc, err := parseLine(line)
		if err != nil {
			return fmt.Errorf("%s:%d: %w", rf.path, n, err)
		}
		rf.lines = append(rf.lines, rule{line: n, domain: d, include: inc})
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("%s: %w", rf.path, err)
	}
	if len(rf.lines) == 0 {
		return fmt.Errorf("%s: no rules", rf.path)
	}
	return nil
}
