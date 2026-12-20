package ycoder

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type DecodeConfig struct {
	// Delete input files if decoded successfully
	Delete bool
	// Force overwrites existing file(s) if true.
	Force bool
	// Keep output files that contain errors
	Keep bool
	// OutputDir is the directory to emit decoded files to.
	OutputDir string
}

// DefaultDecodeConfig returns a sane, default configuration for decoding files.
func DefaultDecodeConfig() DecodeConfig {
	return DecodeConfig{
		Delete:    false,
		Force:     false,
		Keep:      true,
		OutputDir: ".",
	}
}

func DecodeFiles(conf DecodeConfig, files []string) error {
	var errs []error
	for _, file := range files {
		errs = append(errs, DecodeFile(conf, file))
	}
	// Join discards nil errors, and returns nil if there are no others.
	return errors.Join(errs...)
}

func DecodeFile(conf DecodeConfig, file string) error {
	// Open the input file.
	inFile, err := os.Open(file)
	if err != nil {
		return err
	}
	defer inFile.Close()

	var fields map[string]string
	inScanner := bufio.NewScanner(inFile)

	// Skip any headers until the "=ybegin" line is found.
	for inScanner.Scan() {
		if after, found := strings.CutPrefix(inScanner.Text(), Ybegin); found {
			fields = parseMarkerLine(after)
			break
		}
	}

	// If the begin marker contained `part` and `total` keys, then the next
	// line should be a part marker with starting and final file position for
	// the data being decoded.
	partNum, hasPart := fields["part"]
	_, hasTotal := fields["total"]
	if hasPart && hasTotal {
		if !inScanner.Scan() || !strings.HasPrefix(inScanner.Text(), Ypart) {
			return fmt.Errorf("Part not found in file: %s", file)
		}
		maps.Copy(fields, parseMarkerLine(strings.TrimPrefix(inScanner.Text(), Ypart)))
	}

	// Create the output file. Only the first part of a multipart file may
	// create it exclusively; later parts are written into the same file.
	flags := os.O_WRONLY | os.O_CREATE
	if !conf.Force && (!hasPart || partNum == "1") {
		flags |= os.O_EXCL
	}
	outName, hasName := fields["name"]
	if !hasName {
		return fmt.Errorf("Name not found in file: %s", file)
	}
	outFile, err := os.OpenFile(filepath.Join(conf.OutputDir, outName), flags, 0o666)
	if err != nil {
		return err
	}
	defer outFile.Close()

	// Set the final size of the output file
	size, err := intField(fields, "size", "Size", file)
	if err != nil {
		return err
	}
	outFile.Truncate(size)

	// If this is a multipart file, seek to the correct starting position
	if hasPart {
		begin, err := intField(fields, "begin", "Begin", file)
		if err != nil {
			return err
		}
		// `begin` is 1-based, per the spec.
		if _, err = outFile.Seek(begin-1, io.SeekStart); err != nil {
			return err
		}
	}

	return decodeBody(outFile, inScanner)
}

// intField parses the integer value of a marker field. The label and file are
// used to describe a missing field in the returned error.
func intField(fields map[string]string, key, label, file string) (int64, error) {
	value, found := fields[key]
	if !found {
		return 0, fmt.Errorf("%s not found in file: %s", label, file)
	}
	return strconv.ParseInt(value, 10, 64)
}

// decodeBody decodes lines from `in` to `out`, stopping at the line that starts
// with `=yend`.
func decodeBody(out io.Writer, in *bufio.Scanner) error {
	outBuffer := bufio.NewWriter(out)
	yend := []byte(Yend)

	for in.Scan() {
		line := in.Bytes()
		if bytes.HasPrefix(line, yend) {
			break
		}

		// Decode in place. The output is never longer than the input, and the
		// scanner doesn't need the line again.
		n := 0
		escape := false
		for _, b := range line {
			if b == Escape {
				escape = true
				continue
			}
			if escape {
				b -= Crit
				escape = false
			}
			line[n] = b - Answer
			n++
		}
		if _, err := outBuffer.Write(line[:n]); err != nil {
			return err
		}
	}

	if err := in.Err(); err != nil {
		return err
	}
	return outBuffer.Flush()
}

// parseMarkerLine separates the key/value pairs from a yenc marker line. The
// key `name` is a special case because it will always appear as the last item
// on the marker line, and the value may contain spaces.
func parseMarkerLine(line string) map[string]string {
	fields := make(map[string]string)
	line = strings.TrimSpace(line)
	for len(line) > 0 {
		key, rest, found := strings.Cut(line, "=")
		if !found {
			break
		}
		key = strings.TrimSpace(key)
		if key == "name" {
			fields[key] = strings.TrimSpace(rest)
			break
		}
		value, remainder, _ := strings.Cut(rest, " ")
		fields[key] = value
		line = strings.TrimSpace(remainder)
	}
	return fields
}
