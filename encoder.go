package ycoder

import (
	"bufio"
	"bytes"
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
	// Iterate over the files.
	for _, file := range files {
		err := EncodeFile(conf, file)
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

// EncodeFile encodes a single file.
func EncodeFile(conf EncodeConfig, file string) error {
	var err error

	if conf.LineLength == 0 {
		return ErrInvalidLineLength
	}
	if conf.Multipart && conf.MultipartSize == 0 {
		return ErrInvalidMultipartSize
	}

	// Total size of the file.
	var info os.FileInfo
	info, err = os.Stat(file)
	if err != nil {
		return err
	}
	length := uint(info.Size())

	// Base name of the file.
	filename := filepath.Base(file)

	// Open the file for reading.
	var inFile *os.File
	inFile, err = os.Open(file)
	if err != nil {
		return err
	}

	defer inFile.Close()

	if conf.Multipart {
		var errs []error
		wholeCrc := crc32.NewIEEE()
		// Round up so a final, partially filled part is counted, but a file
		// that is an exact multiple of the part size gets no empty extra part.
		// An empty file is still emitted as a single (empty) part.
		numParts := max(1, (length+conf.MultipartSize-1)/conf.MultipartSize)
		numPartFormatter := "%0" + strconv.Itoa(int(countDigits(numParts))) + "d"

		for part := range numParts {
			// Open the output file
			partNum := fmt.Sprintf(numPartFormatter, part+1)
			outName := fmt.Sprintf("%s-%s.%s", filename, partNum, conf.Extension)
			outPath := filepath.Join(conf.OutputDir, outName)
			var outFile *os.File
			outFile, err = createOutput(outPath, conf.Force)
			if err != nil {
				return err
			}
			defer outFile.Close()

			// Write the file header
			_, err = fmt.Fprintf(outFile, "%s part=%d total=%d line=%d size=%d name=%s\r\n", Ybegin, part+1, numParts, conf.LineLength, length, filename)
			if err != nil {
				return err
			}

			// Write the part header
			// `begin` and `end` are 1-based and inclusive, per the spec.
			start := part * conf.MultipartSize
			end := min(start+conf.MultipartSize, length)
			begin := start + 1
			partLen := end - start

			_, err = fmt.Fprintf(outFile, "%s begin=%d end=%d\r\n", Ypart, begin, end)
			if err != nil {
				return err
			}

			// Encode the file contents
			srcFile := io.TeeReader(io.LimitReader(inFile, int64(partLen)), wholeCrc)
			var checksum uint32
			checksum, err = EncodePart(outFile, srcFile, conf.LineLength, partLen)
			if err != nil {
				return err
			}

			// Write the footer
			_, err = fmt.Fprintf(outFile, "%s part=%d total=%d size=%d pcrc32=%08X", Yend, part+1, numParts, partLen, checksum)
			if err != nil {
				return err
			}

			// If this is the final part, add the whole-file CRC32 checksum
			if part+1 == numParts {
				_, err = fmt.Fprintf(outFile, " crc32=%08X", wholeCrc.Sum32())
				if err != nil {
					return err
				}
			}

			// Final CRLF
			_, err = fmt.Fprintf(outFile, "\r\n")
			if err != nil {
				return err
			}
		}

		if len(errs) > 0 {
			return errors.Join(errs...)
		}
	} else {
		// Open the output file
		outName := fmt.Sprintf("%s.%s", filename, conf.Extension)
		outPath := filepath.Join(conf.OutputDir, outName)
		var outFile *os.File
		outFile, err = createOutput(outPath, conf.Force)
		if err != nil {
			return err
		}
		defer outFile.Close()

		// Write the header
		_, err = fmt.Fprintf(outFile, "%s line=%d size=%d name=%s\r\n", Ybegin, conf.LineLength, length, filename)
		if err != nil {
			return err
		}

		// Encode the file contents
		var checksum uint32
		checksum, err = EncodePart(outFile, inFile, conf.LineLength, math.MaxUint)
		if err != nil {
			return err
		}

		// Write the footer
		_, err = fmt.Fprintf(outFile, "%s size=%d crc32=%08X\r\n", Yend, length, checksum)
		if err != nil {
			return err
		}
	}

	return nil
}

// EncodePart encodes part of the input file.
func EncodePart(out io.Writer, in io.Reader, lineLength uint, maxSize uint) (uint32, error) {
	if lineLength == 0 {
		return 0, ErrInvalidLineLength
	}

	// Use buffering for efficiency.
	rd := bufio.NewReader(in)
	wr := bufio.NewWriter(out)

	// CRC32 checksum computed on the input stream.
	var checksum uint32 = 0
	var checksumBuffer bytes.Buffer

	var b byte = 0
	var err error = nil
	var curSize uint = 0

	// Outer loop ends when the Reader has no more bytes (read/EOF error)
	for err == nil && curSize < maxSize {
		lineStart := curSize

		// Inner loop uses the length of the emitted line.
		for l := uint(0); l < lineLength && curSize < maxSize; l++ {
			// Get a byte
			b, err = rd.ReadByte()
			if err != nil {
				break
			}
			curSize++

			// Add the byte to the CRC32 calculation buffer.
			checksumBuffer.WriteByte(b)

			// Encode the byte for writing.
			encodedByte := byte((uint(b) + 42) % 256)

			// If the result is a "critical" value, escape it.
			if isCritical(encodedByte, l, lineLength) {
				l++
				wr.WriteByte(Escape)
				encodedByte = byte((uint(encodedByte) + 64) % 256)
			}

			// Per the "Encoding Technique" section of the spec, if the escape
			// byte was written at the `lineLength` position, the line will be
			// `lineLength + 1` characters long.
			wr.WriteByte(encodedByte)
		}

		// If no bytes were read, the input ended on a line boundary: don't
		// emit an empty line.
		if curSize == lineStart {
			break
		}

		// At the end of each line, update the CRC32 checksum calculation and
		// write the line terminator.
		checksum = crc32.Update(checksum, crc32.IEEETable, checksumBuffer.Bytes())
		checksumBuffer.Reset()

		// bufio.Writer errors are sticky: once a write fails, every later
		// write returns the same error. Checking the final write of each
		// line therefore catches a failure anywhere on that line.
		wr.WriteByte('\r')
		if werr := wr.WriteByte('\n'); werr != nil {
			return 0, werr
		}
	}

	// Only inform the caller of errors other than reaching the end of the `io.Reader`
	if err != nil && err != io.EOF {
		return 0, err
	}

	if err = wr.Flush(); err != nil {
		return 0, err
	}
	return checksum, nil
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
	if n == 0 {
		return 1
	}
	count := uint(0)
	for n != 0 {
		n /= 10
		count++
	}
	return count
}

func encodeByte(b byte) byte {
	return byte((int(b) + 42) % 256)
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
