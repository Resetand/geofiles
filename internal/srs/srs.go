// Package srs renders sing-box rule sets from the resolved DAT categories.
package srs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Resetand/geofiles/internal/category"
	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	pb "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
)

const Version = C.RuleSetVersion1

// WriteAll writes into a fresh staging directory. Exclusive creation catches
// name collisions without holding a second inventory of generated paths.
func WriteAll(dir string, sites *pb.GeoSiteList, ips *pb.GeoIPList) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	ipByName := make(map[string]*pb.GeoIP, len(ips.Entry))
	for _, ip := range ips.Entry {
		name := strings.ToLower(ip.CountryCode)
		if !category.ValidName(name) || ipByName[name] != nil {
			return fmt.Errorf("invalid or duplicate GeoIP category %q", name)
		}
		ipByName[name] = ip
	}
	for _, site := range sites.Entry {
		name := strings.ToLower(site.CountryCode)
		if !category.ValidName(name) || len(site.Domain) == 0 {
			return fmt.Errorf("invalid or empty GeoSite category %q", name)
		}
		base, attrs, err := domainRules(site.Domain)
		if err != nil {
			return fmt.Errorf("geosite-%s: %w", name, err)
		}
		if err := write(dir, "geosite-"+name, base); err != nil {
			return err
		}
		for attr, rule := range attrs {
			if err := write(dir, "geosite-"+name+"@"+attr, *rule); err != nil {
				return err
			}
		}
		if ip := ipByName[name]; ip != nil {
			if err := writeIP(dir, name, ip, &base); err != nil {
				return err
			}
			delete(ipByName, name)
		}
	}
	for name, ip := range ipByName {
		if err := writeIP(dir, name, ip, nil); err != nil {
			return err
		}
	}
	return nil
}

func write(dir, name string, rules ...option.DefaultHeadlessRule) error {
	var set option.PlainRuleSet
	for _, rule := range rules {
		set.Rules = append(set.Rules, option.HeadlessRule{Type: C.RuleTypeDefault, DefaultOptions: rule})
	}
	path := filepath.Join(dir, name+".srs")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	if err := errors.Join(srs.Write(f, set, Version), f.Close()); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
