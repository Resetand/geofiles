package geosite

import (
	"fmt"
	"sort"
	"strings"

	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

// Resolve merges every local rule file into the upstream GeoSiteList.
//
// Behavior:
//   - define files must not exist upstream; extend files must exist upstream.
//   - include: resolves to the final category (uppercased), recursively, for
//     both define and extend targets; cycles are rejected.
//   - upstream entries are preserved in order; touched extend categories get
//     shallow-copied entries with local additions appended; unmodified
//     categories pass through untouched.
//   - define categories are appended after all upstream entries in sorted
//     uppercase order.
//   - additions are deduped per output category by exact marshaled proto
//     (attrs included), first against the existing upstream domains of that
//     category, then against additions added earlier in the same run.
func (r *Resolver) Resolve(list *pb.GeoSiteList) (*pb.GeoSiteList, error) {
	if list == nil {
		return nil, fmt.Errorf("nil upstream geosite list")
	}

	upstream := make(map[string]*pb.GeoSite, len(list.Entry))
	for _, entry := range list.Entry {
		key := strings.ToLower(entry.CountryCode)
		if _, dup := upstream[key]; dup {
			return nil, fmt.Errorf("upstream list has duplicate category %q", key)
		}
		upstream[key] = entry
	}

	for category, rf := range r.files {
		_, exists := upstream[strings.ToLower(category)]
		switch {
		case rf.kind == define && exists:
			return nil, fmt.Errorf("define category %q already exists upstream", category)
		case rf.kind == extend && !exists:
			return nil, fmt.Errorf("extend category %q not found upstream", category)
		}
	}

	cache := map[string]*pb.GeoSite{}
	active := map[string]bool{}

	var build func(category string) (*pb.GeoSite, error)
	build = func(category string) (*pb.GeoSite, error) {
		if site, ok := cache[category]; ok {
			return site, nil
		}
		if active[category] {
			return nil, fmt.Errorf("include cycle at %q", category)
		}
		rf, ok := r.files[category]
		if !ok {
			up := upstream[strings.ToLower(category)]
			if up == nil {
				return nil, fmt.Errorf("unknown category %q", category)
			}
			return up, nil // plain upstream pass-through
		}

		active[category] = true
		defer delete(active, category)

		seen := map[string]bool{}
		// seed the dedup set with this category's upstream domains so local
		// additions never duplicate them
		if rf.kind == extend {
			if up := upstream[strings.ToLower(category)]; up != nil {
				for _, d := range up.Domain {
					seen[domainKey(d)] = true
				}
			}
		}
		additions := make([]*pb.Domain, 0, len(rf.lines))
		add := func(d *pb.Domain) {
			key := domainKey(d)
			if seen[key] {
				return
			}
			seen[key] = true
			additions = append(additions, d)
		}

		// validate + expand: includes first (file order), then own directives
		for _, ln := range rf.lines {
			d, inc, err := parseLine(ln.text)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", rf.path, ln.num, err)
			}
			if inc != "" {
				incCategory := strings.ToUpper(inc)
				if _, known := r.files[incCategory]; !known {
					if _, up := upstream[strings.ToLower(incCategory)]; !up {
						return nil, fmt.Errorf("%s:%d: include %q: unknown category", rf.path, ln.num, inc)
					}
				}
				sub, err := build(incCategory)
				if err != nil {
					return nil, fmt.Errorf("%s:%d: include %q: %w", rf.path, ln.num, inc, err)
				}
				for _, sd := range sub.Domain {
					add(sd)
				}
				continue
			}
			add(d)
		}

		var result *pb.GeoSite
		if rf.kind == extend {
			up := upstream[strings.ToLower(category)]
			domains := make([]*pb.Domain, len(up.Domain), len(up.Domain)+len(additions))
			copy(domains, up.Domain)
			result = &pb.GeoSite{
				CountryCode:  up.CountryCode,
				Domain:       domains,
				ResourceHash: up.ResourceHash,
				Code:         up.Code,
				FilePath:     up.FilePath,
			}
		} else {
			result = &pb.GeoSite{CountryCode: category}
		}
		result.Domain = append(result.Domain, additions...)
		cache[category] = result
		return result, nil
	}

	// build every local category up front so errors surface even for
	// categories only referenced via include
	all := make([]string, 0, len(r.files))
	for category := range r.files {
		all = append(all, category)
	}
	sort.Strings(all)
	for _, category := range all {
		if _, err := build(category); err != nil {
			return nil, err
		}
	}

	// assemble output: upstream order preserved; touched extend entries are
	// replaced in place; define entries appended in sorted order
	out := &pb.GeoSiteList{Entry: make([]*pb.GeoSite, len(list.Entry))}
	replace := map[string]*pb.GeoSite{}
	for _, category := range all {
		site := cache[category]
		if r.files[category].kind == extend {
			replace[strings.ToLower(category)] = site
		}
	}
	for i, entry := range list.Entry {
		if repl, ok := replace[strings.ToLower(entry.CountryCode)]; ok {
			out.Entry[i] = repl
		} else {
			out.Entry[i] = entry
		}
	}
	for _, category := range all {
		if r.files[category].kind == define {
			out.Entry = append(out.Entry, cache[category])
		}
	}
	return out, nil
}

// domainKey marshals a Domain to deterministic bytes as its exact identity
// (attributes included).
func domainKey(d *pb.Domain) string {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(d)
	if err != nil {
		// unreachable for valid Domain values; keep a conservative fallback
		return fmt.Sprintf("\x00fallback:%d:%s", d.Type, d.Value)
	}
	return string(b)
}
