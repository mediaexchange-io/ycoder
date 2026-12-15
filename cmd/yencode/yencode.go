package main

import (
	"errors"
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
	mp := &multipartFlag{config: &config}
	flag.Var(mp, "m", "create multipart output each containing SIZE bytes")
	flag.Var(mp, "multipart", "create multipart output each containing SIZE bytes")
	flag.StringVar(&config.OutputDir, "o", ".", "create output in DIR instead of the current dir")
	flag.StringVar(&config.OutputDir, "output", ".", "create output in DIR instead of the current dir")
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "Usage: yencode [OPTION]... FILE...")
		fmt.Fprintln(out, "Usenet file encoder.")
		fmt.Fprintln(out, "")
		fmt.Fprintln(out, "  -e, --extension=EXT    use EXT for file extension instead of the default")
		fmt.Fprintln(out, "  -f, --force            overwrite existing files, never prompt")
		fmt.Fprintln(out, "  -l, --line=LEN         output lines that are LEN bytes in length")
		fmt.Fprintln(out, "  -m, --multipart[=SIZE] create multipart output each containing SIZE bytes")
		fmt.Fprintln(out, "                         (defaults to 620k if SIZE is not specified)")
		fmt.Fprintln(out, "  -o, --output=DIR       create output in DIR instead of the current dir")
		fmt.Fprintln(out, "      --help             display this help and exit")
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

// multipartFlag lets -m / --multipart be given with or without a size. It
// reports itself as a boolean flag so the flag package accepts a bare "-m";
// a size must then be attached with "=", e.g. "-m=500000".
type multipartFlag struct {
	config *ycoder.EncodeConfig
}

func (f *multipartFlag) String() string { return "" }

func (f *multipartFlag) IsBoolFlag() bool { return true }

func (f *multipartFlag) Set(s string) error {
	f.config.Multipart = true
	if s == "" || s == "true" {
		f.config.MultipartSize = ycoder.DefaultEncodeConfig().MultipartSize
		return nil
	}
	val, err := strconv.ParseUint(s, 10, 0)
	if err != nil {
		return err
	}
	if val == 0 {
		return errors.New("size must be greater than zero")
	}
	f.config.MultipartSize = uint(val)
	return nil
}
