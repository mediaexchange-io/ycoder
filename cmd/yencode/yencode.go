package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"

	"github.com/mediaexchange-io/ycoder"
)

// main is the entrypoint into the encoder.
func main() {
	// Default configuration
	config := ycoder.DefaultEncodeConfig()

	// Flags are taken from the original yencode command.
	flag.StringVar(&config.Extension, "e", "ync", "use EXT for file extension instead of the default")
	flag.StringVar(&config.Extension, "extension", "ync", "use EXT for file extension instead of the default")
	flag.BoolVar(&config.Force, "f", false, "overwrite existing files, never prompt")
	flag.BoolVar(&config.Force, "force", false, "overwrite existing files, never prompt")
	flag.UintVar(&config.LineLength, "l", 128, "output lines that are LEN bytes in length")
	flag.UintVar(&config.LineLength, "line", 128, "output lines that are LEN bytes in length")
	flag.Func("m", "create multipart output each containing SIZE bytes", func(s string) error {
		config.Multipart = true
		if len(s) > 0 {
			val, err := strconv.Atoi(s)
			if err != nil {
				return err
			}
			config.MultipartSize = uint(val)
		} else {
			config.MultipartSize = 620 * 1024
		}
		return nil
	})
	flag.Func("multipart", "create multipart output each containing SIZE bytes", func(s string) error {
		config.Multipart = true
		if len(s) > 0 {
			val, err := strconv.Atoi(s)
			if err != nil {
				return err
			}
			config.MultipartSize = uint(val)
		} else {
			config.MultipartSize = 620 * 1024
		}
		return nil
	})
	flag.StringVar(&config.OutputDir, "o", ".", "create output in DIR instead of the current dir")
	flag.StringVar(&config.OutputDir, "output", ".", "create output in DIR instead of the current dir")
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "Usage: yencode [OPTION]... FILE...")
		fmt.Fprintln(out, "Usenet file encoder.")
		fmt.Fprintln(out, "")
		fmt.Fprintln(out, "  -e, --extension=EXT   use EXT for file extension instead of the default")
		fmt.Fprintln(out, "  -f, --force           overwrite existing files, never prompt")
		fmt.Fprintln(out, "  -l, --line=LEN        output lines that are LEN bytes in length")
		fmt.Fprintln(out, "  -m, --multipart=SIZE  create multipart output each containing SIZE bytes")
		fmt.Fprintln(out, "                        (defaults to 620k if SIZE is not specified)")
		fmt.Fprintln(out, "  -o, --output=DIR      create output in DIR instead of the current dir")
		fmt.Fprintln(out, "      --help            display this help and exit")
		fmt.Fprintln(out, "")
	}
	flag.Parse()

	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "yencode: no input files")
		flag.Usage()
		os.Exit(2)
	}

	err := ycoder.EncodeFiles(config, flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "yencode: error encoding files:\n%v\n", err)
		os.Exit(1)
	}
}
