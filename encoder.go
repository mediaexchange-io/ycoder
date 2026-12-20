package ycoder

import (
	"bufio"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

var (
	// ErrInvalidLineLength is returned when the line length is zero.
	ErrInvalidLineLength = errors.New("line length must be greater than zero")
	// ErrInvalidMultipartSize is returned when multipart encoding is enabled
	// and the part size is zero.
	ErrInvalidMultipartSize = errors.New("multipart size must be greater than zero")
)

type EncodeConfig struct {
	// Extension used for the encoded file(s).
	Extension string
	// Force overwrites existing file(s) if true.
	Force bool
	// LineLength is the number of characters per encoded line.
	LineLength uint
	// Multipart encodes the source as multiple files if true.
	Multipart bool
	// MultipartSize is the size of each file part if Multipart is true.
	MultipartSize uint
	// OutputDir is the directory to emit encoded files to.
	OutputDir string
}

// DefaultEncodeConfig returns a sane, default configuration for encoding files.
func DefaultEncodeConfig() EncodeConfig {
	return EncodeConfig{
		Extension:     "ync",
		Force:         false,
		LineLength:    128,
		Multipart:     false,
		MultipartSize: 620000, // This was 620*1024 but the output didn't match original yencode.
		OutputDir:     ".",
	}
}

// EncodeFiles encodes multiple files and aggregates any errors that occur.
func EncodeFiles(conf EncodeConfig, files []string) error {
	var errs []error
	for _, file := range files {
		errs = append(errs, EncodeFile(conf, file))
	}
	// Join discards nil errors, and returns nil if there are no others.
	return errors.Join(errs...)
}

// EncodeFile encodes a single file.
func EncodeFile(conf EncodeConfig, file string) error {
	if conf.LineLength == 0 {
		return ErrInvalidLineLength
	}
	if conf.Multipart && conf.MultipartSize == 0 {
		return ErrInvalidMultipartSize
	}

	// Total size of the file.
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	length := uint(info.Size())

	// Base name of the file.
	filename := filepath.Base(file)

	// Open the file for reading.
	inFile, err := os.Open(file)
	if err != nil {
		return err
	}
	defer inFile.Close()

	if !conf.Multipart {
		outName := fmt.Sprintf("%s.%s", filename, conf.Extension)
		header := fmt.Sprintf("%s line=%d size=%d name=%s\r\n", Ybegin, conf.LineLength, length, filename)
		return writeEncoded(conf, outName, header, inFile, math.MaxUint, func(checksum uint32) string {
			return fmt.Sprintf("%s size=%d crc32=%08X\r\n", Yend, length, checksum)
		})
	}

	// The whole-file checksum accumulates as each part is read.
	wholeCrc := crc32.NewIEEE()
	in := io.TeeReader(inFile, wholeCrc)

	// Round up so a final, partially filled part is counted, but a file
	// that is an exact multiple of the part size gets no empty extra part.
	// An empty file is still emitted as a single (empty) part.
	numParts := max(1, (length+conf.MultipartSize-1)/conf.MultipartSize)
	partDigits := int(countDigits(numParts))

	for part := range numParts {
		start := part * conf.MultipartSize
		end := min(start+conf.MultipartSize, length)
		partLen := end - start

		outName := fmt.Sprintf("%s-%0*d.%s", filename, partDigits, part+1, conf.Extension)

		// `begin` and `end` are 1-based and inclusive, per the spec.
		header := fmt.Sprintf("%s part=%d total=%d line=%d size=%d name=%s\r\n%s begin=%d end=%d\r\n",
			Ybegin, part+1, numParts, conf.LineLength, length, filename,
			Ypart, start+1, end)

		err = writeEncoded(conf, outName, header, in, partLen, func(checksum uint32) string {
			footer := fmt.Sprintf("%s part=%d total=%d size=%d pcrc32=%08X", Yend, part+1, numParts, partLen, checksum)
			// If this is the final part, add the whole-file CRC32 checksum
			if part+1 == numParts {
				footer += fmt.Sprintf(" crc32=%08X", wholeCrc.Sum32())
			}
			return footer + "\r\n"
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// writeEncoded creates the output file `name` and writes the header, up to
// `maxSize` encoded bytes of `in`, and the footer to it. The footer is a
// function because the checksums aren't known until the data has been encoded.
func writeEncoded(conf EncodeConfig, name, header string, in io.Reader, maxSize uint, footer func(checksum uint32) string) error {
	outFile, err := createOutput(filepath.Join(conf.OutputDir, name), conf.Force)
	if err != nil {
		return err
	}
	defer outFile.Close()

	if _, err = io.WriteString(outFile, header); err != nil {
		return err
	}
	checksum, err := EncodePart(outFile, in, conf.LineLength, maxSize)
	if err != nil {
		return err
	}
	_, err = io.WriteString(outFile, footer(checksum))
	return err
}

// EncodePart encodes up to `maxSize` bytes of the input, and returns the CRC32
// checksum of the bytes that were encoded. It never reads more than `maxSize`
// bytes, so consecutive parts can be encoded from the same `io.Reader`.
func EncodePart(out io.Writer, in io.Reader, lineLength uint, maxSize uint) (uint32, error) {
	if lineLength == 0 {
		return 0, ErrInvalidLineLength
	}

	// The limit is applied beneath the checksum and the buffer so that neither
	// sees bytes beyond this part. It is clamped because `math.MaxUint`, used
	// to mean "no limit", would be negative as an int64.
	limit := int64(min(uint64(maxSize), math.MaxInt64))
	crc := crc32.NewIEEE()

	// Use buffering for efficiency.
	rd := bufio.NewReader(io.TeeReader(io.LimitReader(in, limit), crc))
	wr := bufio.NewWriter(out)

	// bufio.Writer errors are sticky: once a write fails, every later write
	// returns the same error. Checking the final write of each line therefore
	// catches a failure anywhere on that line.
	endLine := func() error {
		_, err := wr.WriteString("\r\n")
		return err
	}

	// Length of the line emitted so far.
	var col uint
	var readErr error

	for {
		var b byte
		b, readErr = rd.ReadByte()
		if readErr != nil {
			break
		}

		// Encode the byte and, if the result is a "critical" value, escape it.
		encoded := encodeByte(b)
		if isCritical(encoded, col, lineLength) {
			wr.WriteByte(Escape)
			encoded += Crit
			col++
		}

		// Per the "Encoding Technique" section of the spec, if the escape
		// byte was written at the `lineLength` position, the line will be
		// `lineLength + 1` characters long.
		wr.WriteByte(encoded)
		col++

		if col >= lineLength {
			if err := endLine(); err != nil {
				return 0, err
			}
			col = 0
		}
	}

	// Terminate the final line if it was only partially filled.
	if col > 0 {
		if err := endLine(); err != nil {
			return 0, err
		}
	}

	// Only inform the caller of errors other than reaching the end of the `io.Reader`
	if readErr != io.EOF {
		return 0, readErr
	}
	if err := wr.Flush(); err != nil {
		return 0, err
	}
	return crc.Sum32(), nil
}

// createOutput creates the output file. Unless force is true, it refuses to
// replace an existing file and returns an error wrapping os.ErrExist.
func createOutput(path string, force bool) (*os.File, error) {
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if !force {
		flags |= os.O_EXCL
	}
	return os.OpenFile(path, flags, 0o666)
}

// countDigits returns the number of digits in a number, e.g. 23456 would return 5
func countDigits(n uint) uint {
	return uint(len(strconv.FormatUint(uint64(n), 10)))
}

// encodeByte shifts a byte by the yEnc offset, wrapping around at 256.
func encodeByte(b byte) byte {
	return b + Answer
}

// isCritical returns `true` if the byte is one of the yEnc "critical" values,
// or if a space or dot appears in the first character of a line.
func isCritical(b byte, l uint, m uint) bool {
	// Critical no matter where they appear in a line.
	crit := b == Null || b == LineFeed || b == CarriageReturn || b == Escape
	// Critical if it's the first character.
	first := l == 0 && (b == Tab || b == Space || b == Dot)
	// Critical if it's the last character.
	last := l == (m-1) && (b == Tab || b == Space)
	return crit || first || last
}
