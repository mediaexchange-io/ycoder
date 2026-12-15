package main

import (
	"flag"
	"fmt"
)

type Config struct {
	// Delete input files if decoded successfully
	Delete bool
	// Force overwrites existing file(s) if true.
	Force bool
	// Keep output files that contain errors
	Keep bool
	// OutputDir is the directory to emit decoded files to.
	OutputDir string
}

// main is the entrypoint into the encoder.
func main() {
	// Default configuration
	config := Config{
		Delete:    false,
		Force:     false,
		Keep:      false,
		OutputDir: ".",
	}
	flag.BoolVar(&config.Delete, "D", false, "delete input files if decoded successfully")
	flag.BoolVar(&config.Delete, "delete", false, "delete input files if decoded successfully")
	flag.BoolVar(&config.Force, "f", false, "overwrite existing files, never prompt")
	flag.BoolVar(&config.Force, "force", false, "overwrite existing files, never prompt")
	flag.BoolVar(&config.Keep, "k", false, "keep output files that contain errors")
	flag.BoolVar(&config.Keep, "keep", false, "keep output files that contain errors")
	flag.StringVar(&config.OutputDir, "o", ".", "create output in DIR instead of the current dir")
	flag.StringVar(&config.OutputDir, "output", ".", "create output in DIR instead of the current dir")
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "Usage: ydecode [OPTION]... FILE...")
		fmt.Fprintln(out, "Usenet file decoder.")
		fmt.Fprintln(out, "")
		fmt.Fprintln(out, "  -D, --delete      delete input files if decoded successfully")
		fmt.Fprintln(out, "  -f, --force       overwrite existing files, never prompt")
		fmt.Fprintln(out, "  -k, --keep        keep output files that contain errors")
		fmt.Fprintln(out, "  -o, --output=DIR      create output in DIR instead of the current dir")
		fmt.Fprintln(out, "      --help            display this help and exit")
		fmt.Fprintln(out, "")
	}
	flag.Parse()
}
