package geosite

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

// Resolve keeps the upstream order and appends definitions in filename order.
// The untouched categories, including very large lists, are shared with input.
func (r *Resolver) Resolve(input *pb.GeoSiteList) (*pb.GeoSiteList, error) {
	out := &pb.GeoSiteList{Entry: slices.Clone(input.GetEntry())}
	out.ProtoReflect().SetUnknown(input.ProtoReflect().GetUnknown())
	index := make(map[string]int, len(out.Entry))
	for i, site := range out.Entry {
		name := strings.ToLower(site.CountryCode)
		if _, ok := index[name]; ok {
			return nil, fmt.Errorf("duplicate upstream category %q", name)
		}
		index[name] = i
	}
	names := slices.Sorted(maps.Keys(r.files))
	for _, name := range names {
		file := r.files[name]
		_, exists := index[name]
		if file.extend && !exists {
			return nil, fmt.Errorf("%s: category missing upstream", file.path)
		}
		if !file.extend && exists {
			return nil, fmt.Errorf("%s: category already exists upstream", file.path)
		}
		if !exists {
			index[name] = len(out.Entry)
			out.Entry = append(out.Entry, &pb.GeoSite{CountryCode: strings.ToUpper(name)})
		}
	}

	resolved := make(map[string]bool)
	var expand func(string, []string) (*pb.GeoSite, error)
	expand = func(name string, chain []string) (*pb.GeoSite, error) {
		i, ok := index[name]
		if !ok {
			return nil, fmt.Errorf("unknown category %q", name)
		}
		file := r.files[name]
		if file == nil || resolved[name] {
			return out.Entry[i], nil
		}
		if slices.Contains(chain, name) {
			return nil, fmt.Errorf("include cycle: %s", strings.Join(append(chain, name), " -> "))
		}
		site := proto.CloneOf(out.Entry[i])
		seen := make(map[string]bool, len(site.Domain))
		for _, d := range site.Domain {
			b, err := proto.Marshal(d)
			if err != nil {
				return nil, err
			}
			seen[string(b)] = true
		}
		for _, line := range file.lines {
			additions := []*pb.Domain{line.domain}
			if line.include != "" {
				sub, err := expand(line.include, append(chain, name))
				if err != nil {
					return nil, fmt.Errorf("%s:%d: %w", file.path, line.line, err)
				}
				additions = sub.Domain
			}
			for _, d := range additions {
				// Type and attributes are part of a rule's identity in DAT.
				b, err := proto.Marshal(d)
				if err != nil {
					return nil, err
				}
				if !seen[string(b)] {
					seen[string(b)] = true
					site.Domain = append(site.Domain, d)
				}
			}
		}
		out.Entry[i] = site
		resolved[name] = true
		return site, nil
	}
	for _, name := range names {
		if _, err := expand(name, nil); err != nil {
			return nil, err
		}
	}
	return out, nil
}
