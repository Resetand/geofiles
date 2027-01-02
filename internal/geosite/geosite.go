// Package geosite merges custom routing rules into an upstream v2fly
// geosite list.
package geosite

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// nameChars is the allowed file-name/include-target alphabet: lowercase
// letters, digits, '!' and '-'.
const nameChars = "abcdefghijklmnopqrstuvwxyz0123456789!-"

// validName reports whether name is a legal rule file name or include target.
func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !strings.ContainsRune(nameChars, r) {
			return false
		}
	}
	return true
}

// kind marks which rules subdirectory a file comes from.
type kind int

const (
	// define files create categories that must not exist upstream.
	define kind = iota
	// extend files add domains to categories that must exist upstream.
	extend
)

// ruleFile is one parsed file under rules/define or rules/extend.
type ruleFile struct {
	kind     kind
	category string // uppercase final category
	path     string // for error messages
	lines    []rawLine
}

// rawLine keeps one non-empty, non-comment line with its 1-based number.
type rawLine struct {
	text string
	num  int
}

// Resolver holds parsed rule files ready to merge into an upstream list.
type Resolver struct {
	files map[string]*ruleFile // uppercase category -> file
}

// Load reads every rule file under rulesDir/define and rulesDir/extend.
// File names must be lowercase [a-z0-9!-]+; the same category must not
// appear in both subdirectories.
func Load(rulesDir string) (*Resolver, error) {
	r := &Resolver{files: map[string]*ruleFile{}}
	subs := []struct {
		dir  string
		kind kind
	}{
		{"define", define},
		{"extend", extend},
	}
	for _, sub := range subs {
		dir := filepath.Join(rulesDir, sub.dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if !validName(e.Name()) {
				return nil, fmt.Errorf("%s: invalid file name %q: want lowercase [a-z0-9!-]+", dir, e.Name())
			}
			category := strings.ToUpper(e.Name())
			if _, dup := r.files[category]; dup {
				return nil, fmt.Errorf("category %q provided by both define/ and extend/", category)
			}
			rf, err := parseRuleFile(filepath.Join(dir, e.Name()), sub.kind, category)
			if err != nil {
				return nil, err
			}
			r.files[category] = rf
		}
	}
	if len(r.files) == 0 {
		return nil, fmt.Errorf("no rule files under %s (need define/ or extend/)", rulesDir)
	}
	return r, nil
}

// parseRuleFile reads one file, keeping non-empty non-comment lines with
// their numbers; directive syntax is validated by parseLine at resolve time
// so include paths can be reported with line numbers.
func parseRuleFile(path string, k kind, category string) (*ruleFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	rf := &ruleFile{kind: k, category: category, path: path}
	sc := bufio.NewScanner(f)
	num := 0
	for sc.Scan() {
		num++
		text := strings.TrimSpace(stripComment(sc.Text()))
		if text == "" {
			continue
		}
		rf.lines = append(rf.lines, rawLine{text: text, num: num})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(rf.lines) == 0 {
		return nil, fmt.Errorf("%s: no rules (empty file)", path)
	}
	return rf, nil
}
