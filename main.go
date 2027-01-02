package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	if err := runCLI(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runCLI(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("geofiles", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var cfg buildConfig
	fs.StringVar(&cfg.geositePath, "geosite", "inputs/geosite.dat", "path to upstream geosite.dat")
	fs.StringVar(&cfg.geoipPath, "geoip", "inputs/geoip.dat", "path to upstream geoip.dat")
	fs.StringVar(&cfg.rulesDir, "rules", "rules", "path to rules directory")
	fs.StringVar(&cfg.outputDir, "output", "dist", "output directory")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	return runBuild(cfg)
}
