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

// DefaultDecodeConfig returns a sane, default configuration for encoding files.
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
	// Iterate over the files.
	for _, file := range files {
		err := DecodeFile(conf, file)
		if err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	} else {
		return nil
	}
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
		bLine := inScanner.Bytes()
		sLine := string(bLine)
		after, found := strings.CutPrefix(sLine, Ybegin)
		if !found {
			continue
		}
		fields = ParseMarkerLine(after)
		break
	}

	// If the begin marker contained `part` and `total` keys, then the next
	// line should be a part marker with starting and final file position for
	// the data being decoded.
	partNum, hasPart := fields["part"]
	_, hasTotal := fields["total"]
	if hasPart && hasTotal {
		if !inScanner.Scan() {
			return errors.New(fmt.Sprintf("Part not found in file: %s", file))
		}
		bLine := inScanner.Bytes()
		sLine := string(bLine)
		after, found := strings.CutPrefix(sLine, Ypart)
		if !found {
			return errors.New(fmt.Sprintf("Part not found in file: %s", file))
		}
		partFields := ParseMarkerLine(after)
		maps.Copy(fields, partFields)
	}

	// Create the output file
	flags := os.O_WRONLY | os.O_CREATE
	if (!conf.Force && !hasPart) || (!conf.Force && hasPart && partNum == "1") {
		flags |= os.O_EXCL
	}
	outName, hasName := fields["name"]
	if !hasName {
		return errors.New(fmt.Sprintf("Name not found in file: %s", file))
	}
	outPath := filepath.Join(conf.OutputDir, outName)
	var outFile *os.File
	outFile, err = os.OpenFile(outPath, flags, 06666)
	if err != nil {
		return err
	}
	defer outFile.Close()

	// Set the final size of the output file
	sizeNum, hasSize := fields["size"]
	if !hasSize {
		return errors.New(fmt.Sprintf("Size not found in file: %s", file))
	}
	var size int64
	size, err = strconv.ParseInt(sizeNum, 10, 64)
	if err != nil {
		return err
	}
	outFile.Truncate(size)

	// If this is a multipart file, seek to the correct starting position
	if hasPart {
		beginNum, hasBegin := fields["begin"]
		if !hasBegin {
			return errors.New(fmt.Sprintf("Begin not found in file: %s", file))
		}
		var begin int64
		begin, err = strconv.ParseInt(beginNum, 10, 64)
		if err != nil {
			return err
		}
		// `begin` is 1-based, per the spec.
		_, err = outFile.Seek(begin-1, io.SeekStart)
		if err != nil {
			return err
		}
	}

	outBuffer := bufio.NewWriter(outFile)

	// Read each line. Stop when a line starting with `=yend` is found.
	// Decode the line into `outFile`
	for inScanner.Scan() {
		bLine := inScanner.Bytes()
		sLine := string(bLine)
		if strings.HasPrefix(sLine, Yend) {
			break
		}

		var escape bool
		for _, b := range bLine {
			if b == Escape {
				escape = true
				continue
			}
			if escape {
				b -= 106 // 64 + 42
				escape = false
			} else {
				b -= 42
			}
			err = outBuffer.WriteByte(b)
			if err != nil {
				return err
			}
		}
	}

	if err := inScanner.Err(); err != nil {
		return err
	}
	return outBuffer.Flush()
}

// ParseMarkerLine separates the key/value pairs from a yenc marker line. The
// key `name` is a special case because it will always appear as the last item
// on the marker line, and the value may contain spaces.
func ParseMarkerLine(line string) map[string]string {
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

// ReadLine reads a line delimited with either "\n" or "\r\n"
func ReadLine(in *bufio.Reader) (b []byte, err error) {
	var buf bytes.Buffer
	var isPrefix = true

	for isPrefix && err == nil {
		var line []byte
		line, isPrefix, err = in.ReadLine()
		buf.Write(line)
	}

	b = buf.Bytes()
	return
}
