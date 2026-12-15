package ycoder

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Decode converts ASCII text to binary data using the yEnc algorithm.
func Decode(out io.Writer, in io.Reader) (err error) {
	err = nil

	// Buffer the input and output
	rd := bufio.NewReader(in)
	wr := bufio.NewWriter(out)

	var outLength uint32 = 0
	var isEscape bool = false
	var header map[string]string = nil
	//var part   map[string]string = nil
	var footer map[string]string = nil

	for {
		// Read the next encoded line.
		buf, err := ReadLine(rd)
		if err != nil {
			break
		}

		line := string(buf)

		// Ignore lines that appear before the ybegin marker line
		if header == nil && !strings.HasPrefix(line, "=ybegin") {
			continue
		}

		// Ignore lines that appear after the yenc marker line
		if footer != nil {
			continue
		}

		// Process the header if it hasn't already been encountered.
		if strings.HasPrefix(line, Ybegin) {
			if header != nil {
				err = errors.New("ybegin marker line found multiple times")
				break
			}
			header = ParseMarkerLine(line)
			continue
		}

		// Process the multi-part header
		if strings.HasPrefix(line, Ypart) {
			// Need to handle this...
			//part = ParseMarkerLine(line)
			continue
		}

		// Process the footer if it hasn't already been encountered.
		if strings.HasPrefix(line, Yend) {
			if footer != nil {
				err = errors.New("yend marker line found multiple times")
				break
			}
			if header == nil {
				err = errors.New("yend marker line cannot appear before ybegin marker line")
				break
			}
			footer = ParseMarkerLine(line)
			continue
		}

		// Process encoded lines
		for _, b := range buf {
			if b == Escape {
				isEscape = true
				continue
			}

			if isEscape {
				isEscape = false
				b -= Crit
			}
			b -= Answer

			if err = wr.WriteByte(b); err != nil {
				// The outer loop will terminate due to the err != nil condition
				break
			}
			outLength++
		}
	}

	_ = wr.Flush()

	// Validation time
	if header["size"] != footer["size"] {
		err = errors.New(fmt.Sprintf("ybegin size [%s] and yend size [%s] do not match", header["size"], footer["size"]))
		return
	}

	if header["size"] != strconv.FormatUint(uint64(outLength), 10) {
		err = errors.New(fmt.Sprintf("read size [%s] and stored size [%d] do not match", header["size"], outLength))
	}

	return
}

// ParseData decodes the main body of the encoded message.
func ParseData(out *bufio.Writer, in *bufio.Reader) (size uint32, err error) {
	size = 0
	err = nil
	isEscape := false

	for {
		// If the next line starts with `=y` then it's a marker line and decoding is finished.
		isMarker, err := IsMarkerLine(in)
		if err != nil || isMarker {
			break
		}

		// Read the next line
		buf, err := ReadLine(in)
		if err != nil {
			break
		}

		// Decode the line
		for _, b := range buf {
			if b == Escape {
				isEscape = true
				continue
			}

			if isEscape {
				isEscape = false
				b -= Crit
			}
			b -= Answer

			if err = out.WriteByte(b); err != nil {
				break
			}

			size++
		}
	}

	return
}

// IsMarkerLine returns `true` if the line starts with the characters `=y`.
// This simply peeks at the input stream without removing anything so that
// the line may be parsed normally.
func IsMarkerLine(in *bufio.Reader) (isMarker bool, err error) {
	var peek []byte
	peek, err = in.Peek(2)
	if err == nil {
		isMarker = peek[0] == 0x0D && peek[1] == 0x0A
	}
	return
}

// ParseMarkerLine parses a line that uses the format, `prefix key=value key=value...`
func ParseMarkerLine(line string) map[string]string {
	marker := make(map[string]string)
	entries := strings.Split(line, " ")
	for _, e := range entries {
		if strings.Contains(e, "=") {
			parts := strings.Split(e, "=")
			marker[parts[0]] = parts[1]
		}
	}
	return marker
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
