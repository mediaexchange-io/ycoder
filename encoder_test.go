package ycoder

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/aegisdesign-io/assert"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

var errBoom = errors.New("boom")

// errWriter is an io.Writer that always fails.
type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errBoom }

// enc returns the yEnc encoding of a single byte, without escaping.
func enc(b byte) byte { return b + Answer }

// raw returns the byte that encodes to the given output byte, i.e. the inverse
// of enc. Useful for constructing inputs that produce critical characters.
func raw(encoded byte) byte { return encoded - Answer }

// writeTemp writes data to a file named name inside dir and returns its path.
func writeTemp(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	return path
}

// readFile reads the file at path, failing the test on error.
func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

// allBytes returns every byte value 0..255, repeated n times.
func allBytes(n int) []byte {
	out := make([]byte, 0, 256*n)
	for range n {
		for b := range 256 {
			out = append(out, byte(b))
		}
	}
	return out
}

// randomBytes returns n deterministic pseudo-random bytes.
func randomBytes(n int) []byte {
	r := rand.New(rand.NewPCG(0x5eed, 0xc0de))
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(r.UintN(256))
	}
	return out
}

// encodedFile is an encoded yEnc file split into its components.
type encodedFile struct {
	Header map[string]string
	Part   map[string]string
	Footer map[string]string
	// Lines holds the raw (still encoded) data lines, without terminators.
	Lines [][]byte
	// Data holds the decoded data.
	Data []byte
}

// parseEncoded splits an encoded file into its marker lines and data lines and
// decodes the data. It is deliberately independent of Decode so the encoder
// can be verified even where Decode is incomplete (e.g. multipart).
func parseEncoded(t *testing.T, encoded []byte) encodedFile {
	t.Helper()

	if !bytes.HasSuffix(encoded, []byte("\r\n")) {
		t.Fatalf("encoded output does not end with CRLF: %q", tail(encoded))
	}

	var ef encodedFile
	lines := bytes.Split(bytes.TrimSuffix(encoded, []byte("\r\n")), []byte("\r\n"))
	for _, line := range lines {
		s := string(line)
		switch {
		case strings.HasPrefix(s, Ybegin+" "):
			ef.Header = parseMarker(s)
		case strings.HasPrefix(s, Ypart+" "):
			ef.Part = parseMarker(s)
		case strings.HasPrefix(s, Yend+" "):
			ef.Footer = parseMarker(s)
		default:
			if ef.Header == nil || ef.Footer != nil {
				t.Fatalf("data line outside of =ybegin/=yend: %q", s)
			}
			ef.Lines = append(ef.Lines, line)
			escaped := false
			for _, b := range line {
				if b == Escape && !escaped {
					escaped = true
					continue
				}
				if escaped {
					b -= Crit
					escaped = false
				}
				ef.Data = append(ef.Data, b-Answer)
			}
			if escaped {
				t.Fatalf("data line ends with a lone escape character: %q", s)
			}
		}
	}

	if ef.Header == nil {
		t.Fatalf("no %s line found", Ybegin)
	}
	if ef.Footer == nil {
		t.Fatalf("no %s line found", Yend)
	}
	return ef
}

// parseMarker parses the key=value pairs of a marker line, dropping the
// marker itself (e.g. "=ybegin") so only the line's parameters remain.
func parseMarker(line string) map[string]string {
	_, params, _ := strings.Cut(line, " ")
	return ParseMarkerLine(params)
}

// tail returns at most the last 32 bytes of b, for error messages.
func tail(b []byte) []byte {
	if len(b) > 32 {
		return b[len(b)-32:]
	}
	return b
}

// crcHex formats a CRC32 the way the encoder writes it.
func crcHex(data []byte) string {
	return fmt.Sprintf("%08X", crc32.ChecksumIEEE(data))
}

// assertSameBytes compares two byte slices and reports the first difference
// instead of dumping potentially huge binary blobs.
func assertSameBytes(t *testing.T, name string, actual, expected []byte) {
	t.Helper()
	if bytes.Equal(actual, expected) {
		return
	}
	n := min(len(actual), len(expected))
	i := 0
	for i < n && actual[i] == expected[i] {
		i++
	}
	t.Errorf("%s: contents differ at offset %d (actual length %d, expected length %d)",
		name, i, len(actual), len(expected))
}

// encodeConfig returns the default configuration writing into dir.
// decodeFile decodes the yEnc file at path with DecodeFile into a fresh
// directory, so the output never collides with the encoder's source file, and
// returns the contents of the decoded file called name.
func decodeFile(t *testing.T, path, name string) []byte {
	t.Helper()
	conf := DefaultDecodeConfig()
	conf.OutputDir = t.TempDir()
	err := DecodeFile(conf, path)
	assert.With(t).That(err).IsOk()
	return readFile(t, filepath.Join(conf.OutputDir, name))
}

func encodeConfig(dir string) EncodeConfig {
	conf := DefaultEncodeConfig()
	conf.OutputDir = dir
	return conf
}

// ---------------------------------------------------------------------------
// DefaultEncodeConfig
// ---------------------------------------------------------------------------

func TestDefaultEncodeConfig(t *testing.T) {
	expected := EncodeConfig{
		Extension:     "ync",
		Force:         false,
		LineLength:    128,
		Multipart:     false,
		MultipartSize: 620 * 1024,
		OutputDir:     ".",
	}

	assert.With(t).
		That(DefaultEncodeConfig()).
		IsEqualTo(expected)
}

// ---------------------------------------------------------------------------
// countDigits
// ---------------------------------------------------------------------------

func TestCountDigits(t *testing.T) {
	cases := []struct {
		n        uint
		expected uint
	}{
		{0, 1},
		{1, 1},
		{9, 1},
		{10, 2},
		{99, 2},
		{100, 3},
		{999, 3},
		{1000, 4},
		{23456, 5},
		{math.MaxUint, uint(len(strconv.FormatUint(math.MaxUint, 10)))},
	}

	for _, c := range cases {
		t.Run(strconv.FormatUint(uint64(c.n), 10), func(t *testing.T) {
			assert.With(t).
				That(countDigits(c.n)).
				IsEqualTo(c.expected)
		})
	}
}

// ---------------------------------------------------------------------------
// encodeByte
// ---------------------------------------------------------------------------

func TestEncodeByte(t *testing.T) {
	cases := []struct {
		in       byte
		expected byte
	}{
		{0, 42},
		{1, 43},
		{213, 255},
		{214, 0}, // wraps around
		{255, 41},
	}

	for _, c := range cases {
		t.Run(strconv.Itoa(int(c.in)), func(t *testing.T) {
			assert.With(t).
				That(encodeByte(c.in)).
				IsEqualTo(c.expected)
		})
	}
}

func TestEncodeByte_AllValuesAreAddFortyTwoModulo256(t *testing.T) {
	for b := range 256 {
		if got, want := encodeByte(byte(b)), byte((b+42)%256); got != want {
			t.Errorf("encodeByte(%d) = %d, expected %d", b, got, want)
		}
	}
}

// ---------------------------------------------------------------------------
// isCritical
// ---------------------------------------------------------------------------

func TestIsCritical_AlwaysCriticalAnywhereInLine(t *testing.T) {
	const lineLength = 128
	for _, b := range []byte{Null, LineFeed, CarriageReturn, Escape} {
		for _, pos := range []uint{0, 1, lineLength / 2, lineLength - 1} {
			t.Run(fmt.Sprintf("0x%02X@%d", b, pos), func(t *testing.T) {
				assert.With(t).
					That(isCritical(b, pos, lineLength)).
					IsTrue()
			})
		}
	}
}

func TestIsCritical_TabAndSpaceAtStartOrEndOfLine(t *testing.T) {
	const lineLength = 128
	for _, b := range []byte{Tab, Space} {
		t.Run(fmt.Sprintf("0x%02X", b), func(t *testing.T) {
			assert.With(t).That(isCritical(b, 0, lineLength)).IsTrue()
			assert.With(t).That(isCritical(b, lineLength-1, lineLength)).IsTrue()
			assert.With(t).That(isCritical(b, 1, lineLength)).IsFalse()
			assert.With(t).That(isCritical(b, lineLength/2, lineLength)).IsFalse()
			assert.With(t).That(isCritical(b, lineLength-2, lineLength)).IsFalse()
		})
	}
}

func TestIsCritical_DotOnlyAtStartOfLine(t *testing.T) {
	const lineLength = 128
	assert.With(t).That(isCritical(Dot, 0, lineLength)).IsTrue()
	assert.With(t).That(isCritical(Dot, 1, lineLength)).IsFalse()
	assert.With(t).That(isCritical(Dot, lineLength/2, lineLength)).IsFalse()
	assert.With(t).That(isCritical(Dot, lineLength-1, lineLength)).IsFalse()
}

func TestIsCritical_OrdinaryBytesAreNeverCritical(t *testing.T) {
	const lineLength = 128
	special := map[byte]bool{
		Null: true, Tab: true, LineFeed: true, CarriageReturn: true,
		Space: true, Dot: true, Escape: true,
	}
	for b := range 256 {
		if special[byte(b)] {
			continue
		}
		for _, pos := range []uint{0, 1, lineLength - 1} {
			if isCritical(byte(b), pos, lineLength) {
				t.Errorf("isCritical(0x%02X, %d, %d) = true, expected false", b, pos, lineLength)
			}
		}
	}
}

func TestIsCritical_LineLengthOfOne(t *testing.T) {
	// With a line length of 1, position 0 is both the first and last
	// character, so Tab, Space and Dot are all critical there.
	for _, b := range []byte{Tab, Space, Dot} {
		assert.With(t).
			That(isCritical(b, 0, 1)).
			IsTrue()
	}
}

// ---------------------------------------------------------------------------
// EncodePart
// ---------------------------------------------------------------------------

func TestEncodePart_SimpleInput(t *testing.T) {
	in := []byte("abc")
	var out bytes.Buffer

	checksum, err := EncodePart(&out, bytes.NewReader(in), 128, math.MaxUint)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(out.String()).
		IsEqualTo(string([]byte{enc('a'), enc('b'), enc('c'), '\r', '\n'}))
	assert.With(t).
		That(checksum).
		IsEqualTo(crc32.ChecksumIEEE(in))
}

func TestEncodePart_EmptyInput(t *testing.T) {
	var out bytes.Buffer

	checksum, err := EncodePart(&out, bytes.NewReader(nil), 128, math.MaxUint)

	assert.With(t).That(err).IsOk()
	assert.With(t).That(checksum).IsEqualTo(uint32(0))
	assert.With(t).That(out.String()).IsEqualTo("")
}

func TestEncodePart_ZeroLineLength(t *testing.T) {
	var out bytes.Buffer

	_, err := EncodePart(&out, strings.NewReader("abc"), 0, math.MaxUint)

	assert.With(t).That(err).Wraps(ErrInvalidLineLength)
	assert.With(t).That(out.String()).IsEqualTo("")
}

func TestEncodePart_ZeroMaxSize(t *testing.T) {
	var out bytes.Buffer

	checksum, err := EncodePart(&out, strings.NewReader("abc"), 128, 0)

	assert.With(t).That(err).IsOk()
	assert.With(t).That(checksum).IsEqualTo(uint32(0))
	assert.With(t).That(out.String()).IsEqualTo("")
}

func TestEncodePart_WrapsLinesAtLineLength(t *testing.T) {
	in := []byte("AAAAAAAAAA") // 10 bytes
	var out bytes.Buffer

	_, err := EncodePart(&out, bytes.NewReader(in), 4, math.MaxUint)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(out.String()).
		IsEqualTo("kkkk\r\nkkkk\r\nkk\r\n")
}

func TestEncodePart_InputIsExactMultipleOfLineLength(t *testing.T) {
	// A final, empty data line should not be emitted when the input ends
	// exactly on a line boundary.
	in := []byte("AAAAAAAA") // 8 bytes, 2 full lines of 4
	var out bytes.Buffer

	_, err := EncodePart(&out, bytes.NewReader(in), 4, math.MaxUint)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(out.String()).
		IsEqualTo("kkkk\r\nkkkk\r\n")
}

func TestEncodePart_EscapesAlwaysCriticalCharacters(t *testing.T) {
	cases := []struct {
		name     string
		encoded  byte
		expected string
	}{
		{"Null", Null, "=@"},
		{"LineFeed", LineFeed, "=J"},
		{"CarriageReturn", CarriageReturn, "=M"},
		{"Escape", Escape, "=}"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Surround the critical byte with ordinary ones so it is escaped
			// in the middle of a line, not only at the edges.
			in := []byte{'A', raw(c.encoded), 'A'}
			var out bytes.Buffer

			_, err := EncodePart(&out, bytes.NewReader(in), 128, math.MaxUint)

			assert.With(t).That(err).IsOk()
			assert.With(t).
				That(out.String()).
				IsEqualTo("k" + c.expected + "k\r\n")
		})
	}
}

func TestEncodePart_EscapesTabSpaceAndDotAtStartOfLine(t *testing.T) {
	cases := []struct {
		name     string
		encoded  byte
		expected string
	}{
		{"Tab", Tab, "=I"},
		{"Space", Space, "=`"},
		{"Dot", Dot, "=n"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := []byte{raw(c.encoded), 'A'}
			var out bytes.Buffer

			_, err := EncodePart(&out, bytes.NewReader(in), 128, math.MaxUint)

			assert.With(t).That(err).IsOk()
			assert.With(t).
				That(out.String()).
				IsEqualTo(c.expected + "k\r\n")
		})
	}
}

func TestEncodePart_EscapesTabAndSpaceAtEndOfLine(t *testing.T) {
	cases := []struct {
		name     string
		encoded  byte
		expected string
	}{
		{"Tab", Tab, "=I"},
		{"Space", Space, "=`"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := []byte{'A', 'A', raw(c.encoded), 'A'}
			var out bytes.Buffer

			_, err := EncodePart(&out, bytes.NewReader(in), 3, math.MaxUint)

			assert.With(t).That(err).IsOk()
			// The escape sequence makes the first line one character longer
			// than the configured line length, as permitted by the spec.
			assert.With(t).
				That(out.String()).
				IsEqualTo("kk" + c.expected + "\r\nk\r\n")
		})
	}
}

func TestEncodePart_DoesNotEscapeTabSpaceOrDotInMiddleOfLine(t *testing.T) {
	in := []byte{'A', raw(Tab), raw(Space), raw(Dot), 'A'}
	var out bytes.Buffer

	_, err := EncodePart(&out, bytes.NewReader(in), 128, math.MaxUint)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(out.String()).
		IsEqualTo("k\t .k\r\n")
}

func TestEncodePart_DoesNotEscapeDotAtEndOfLine(t *testing.T) {
	in := []byte{'A', 'A', raw(Dot), 'A'}
	var out bytes.Buffer

	_, err := EncodePart(&out, bytes.NewReader(in), 3, math.MaxUint)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(out.String()).
		IsEqualTo("kk.\r\nk\r\n")
}

func TestEncodePart_EscapeCharacterCountsTowardLineLength(t *testing.T) {
	// The escape occupies a column, so only two more bytes fit on the line.
	in := []byte{raw(Null), 'A', 'A', 'A', 'A'}
	var out bytes.Buffer

	_, err := EncodePart(&out, bytes.NewReader(in), 4, math.MaxUint)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(out.String()).
		IsEqualTo("=@kk\r\nkk\r\n")
}

func TestEncodePart_LinesNeverExceedLineLengthPlusOne(t *testing.T) {
	in := append(allBytes(8), randomBytes(10000)...)

	for _, lineLength := range []uint{1, 2, 3, 4, 7, 64, 128, 997} {
		t.Run(strconv.Itoa(int(lineLength)), func(t *testing.T) {
			var out bytes.Buffer
			_, err := EncodePart(&out, bytes.NewReader(in), lineLength, math.MaxUint)
			assert.With(t).That(err).IsOk()

			lines := bytes.Split(bytes.TrimSuffix(out.Bytes(), []byte("\r\n")), []byte("\r\n"))
			for i, line := range lines {
				if uint(len(line)) > lineLength+1 {
					t.Fatalf("line %d has length %d, expected at most %d", i, len(line), lineLength+1)
				}
			}
		})
	}
}

func TestEncodePart_OutputNeverContainsBareCriticalCharacters(t *testing.T) {
	in := append(allBytes(8), randomBytes(10000)...)
	const lineLength = 16
	var out bytes.Buffer

	_, err := EncodePart(&out, bytes.NewReader(in), lineLength, math.MaxUint)
	assert.With(t).That(err).IsOk()

	lines := bytes.Split(bytes.TrimSuffix(out.Bytes(), []byte("\r\n")), []byte("\r\n"))
	for i, line := range lines {
		if len(line) == 0 {
			continue
		}
		if bytes.ContainsAny(line, "\x00\r\n") {
			t.Errorf("line %d contains NUL, CR or LF: %q", i, line)
		}
		if first := line[0]; first == Tab || first == Space || first == Dot {
			t.Errorf("line %d starts with an unescaped 0x%02X: %q", i, first, line)
		}
		if last := line[len(line)-1]; last == Tab || last == Space {
			t.Errorf("line %d ends with an unescaped 0x%02X: %q", i, last, line)
		}
		if line[len(line)-1] == Escape {
			// An escape must always be followed by the escaped character on
			// the same line ('=' itself is encoded as "=}").
			t.Errorf("line %d ends with an escape character: %q", i, line)
		}
	}
}

func TestEncodePart_ChecksumSpansMultipleLines(t *testing.T) {
	in := randomBytes(5000)
	var out bytes.Buffer

	checksum, err := EncodePart(&out, bytes.NewReader(in), 128, math.MaxUint)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(checksum).
		IsEqualTo(crc32.ChecksumIEEE(in))
}

func TestEncodePart_RespectsMaxSize(t *testing.T) {
	in := []byte("abcdefgh")
	var out bytes.Buffer

	checksum, err := EncodePart(&out, bytes.NewReader(in), 128, 3)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(out.String()).
		IsEqualTo(string([]byte{enc('a'), enc('b'), enc('c'), '\r', '\n'}))
	assert.With(t).
		That(checksum).
		IsEqualTo(crc32.ChecksumIEEE([]byte("abc")))
}

func TestEncodePart_MaxSizeOnLineBoundaryHasNoTrailingBlankLine(t *testing.T) {
	in := []byte("AAAAAAAAAAAA")
	var out bytes.Buffer

	_, err := EncodePart(&out, bytes.NewReader(in), 4, 8)

	assert.With(t).That(err).IsOk()
	assert.With(t).
		That(out.String()).
		IsEqualTo("kkkk\r\nkkkk\r\n")
}

func TestEncodePart_ReturnsReadError(t *testing.T) {
	var out bytes.Buffer

	checksum, err := EncodePart(&out, iotest.ErrReader(errBoom), 128, math.MaxUint)

	assert.With(t).That(err).Wraps(errBoom)
	assert.With(t).That(checksum).IsEqualTo(uint32(0))
}

func TestEncodePart_ReturnsReadErrorAfterPartialData(t *testing.T) {
	in := io.MultiReader(strings.NewReader("abc"), iotest.ErrReader(errBoom))
	var out bytes.Buffer

	_, err := EncodePart(&out, in, 128, math.MaxUint)

	assert.With(t).That(err).Wraps(errBoom)
}

func TestEncodePart_HandlesOneByteReader(t *testing.T) {
	// Short reads from the underlying reader must not change the output.
	in := randomBytes(1000)
	var expected, actual bytes.Buffer

	_, err := EncodePart(&expected, bytes.NewReader(in), 128, math.MaxUint)
	assert.With(t).That(err).IsOk()

	_, err = EncodePart(&actual, iotest.OneByteReader(bytes.NewReader(in)), 128, math.MaxUint)
	assert.With(t).That(err).IsOk()

	assertSameBytes(t, "one-byte reader", actual.Bytes(), expected.Bytes())
}

func TestEncodePart_ReturnsWriteError(t *testing.T) {
	in := randomBytes(1000)

	_, err := EncodePart(errWriter{}, bytes.NewReader(in), 128, math.MaxUint)

	assert.With(t).That(err).Wraps(errBoom)
}

// ---------------------------------------------------------------------------
// EncodeFile: single part
// ---------------------------------------------------------------------------

func TestEncodeFile_SinglePartFormat(t *testing.T) {
	dir := t.TempDir()
	data := []byte("hello")
	src := writeTemp(t, dir, "hello.txt", data)

	err := EncodeFile(encodeConfig(dir), src)
	assert.With(t).That(err).IsOk()

	expected := "=ybegin line=128 size=5 name=hello.txt\r\n" +
		string([]byte{enc('h'), enc('e'), enc('l'), enc('l'), enc('o')}) + "\r\n" +
		"=yend size=5 crc32=" + crcHex(data) + "\r\n"

	assert.With(t).
		That(string(readFile(t, filepath.Join(dir, "hello.txt.ync")))).
		IsEqualTo(expected)
}

func TestEncodeFile_SinglePartRoundTripsThroughDecode(t *testing.T) {
	data := append(allBytes(4), randomBytes(20000)...)

	for _, lineLength := range []uint{1, 2, 3, 7, 128, 997} {
		t.Run(strconv.Itoa(int(lineLength)), func(t *testing.T) {
			dir := t.TempDir()
			src := writeTemp(t, dir, "data.bin", data)
			conf := encodeConfig(dir)
			conf.LineLength = lineLength

			err := EncodeFile(conf, src)
			assert.With(t).That(err).IsOk()

			encoded := readFile(t, filepath.Join(dir, "data.bin.ync"))
			decoded := decodeFile(t, filepath.Join(dir, "data.bin.ync"), "data.bin")
			assertSameBytes(t, "decoded", decoded, data)

			ef := parseEncoded(t, encoded)
			assert.With(t).That(ef.Header["line"]).IsEqualTo(strconv.Itoa(int(lineLength)))
			assert.With(t).That(ef.Header["size"]).IsEqualTo(strconv.Itoa(len(data)))
			assert.With(t).That(ef.Header["name"]).IsEqualTo("data.bin")
			assert.With(t).That(ef.Footer["size"]).IsEqualTo(strconv.Itoa(len(data)))
			assert.With(t).That(ef.Footer["crc32"]).IsEqualTo(crcHex(data))
		})
	}
}

func TestEncodeFile_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "empty.bin", nil)

	err := EncodeFile(encodeConfig(dir), src)
	assert.With(t).That(err).IsOk()

	ef := parseEncoded(t, readFile(t, filepath.Join(dir, "empty.bin.ync")))
	assert.With(t).That(ef.Header["size"]).IsEqualTo("0")
	assert.With(t).That(ef.Footer["size"]).IsEqualTo("0")
	assert.With(t).That(ef.Footer["crc32"]).IsEqualTo("00000000")
	assert.With(t).That(len(ef.Lines)).IsEqualTo(0)
	assert.With(t).That(len(ef.Data)).IsEqualTo(0)
}

func TestEncodeFile_SinglePartExactMultipleOfLineLengthRoundTrips(t *testing.T) {
	dir := t.TempDir()
	data := randomBytes(4 * 128)
	src := writeTemp(t, dir, "data.bin", data)

	err := EncodeFile(encodeConfig(dir), src)
	assert.With(t).That(err).IsOk()

	encoded := readFile(t, filepath.Join(dir, "data.bin.ync"))
	ef := parseEncoded(t, encoded)
	for i, line := range ef.Lines {
		if len(line) == 0 {
			t.Errorf("data line %d is empty", i)
		}
	}

	decoded := decodeFile(t, filepath.Join(dir, "data.bin.ync"), "data.bin")
	assertSameBytes(t, "decoded", decoded, data)
}

func TestEncodeFile_ZeroLineLength(t *testing.T) {
	for _, multipart := range []bool{false, true} {
		t.Run("multipart="+strconv.FormatBool(multipart), func(t *testing.T) {
			dir := t.TempDir()
			src := writeTemp(t, dir, "file.dat", []byte("x"))
			outDir := filepath.Join(dir, "out")
			if err := os.Mkdir(outDir, 0o755); err != nil {
				t.Fatal(err)
			}
			conf := encodeConfig(outDir)
			conf.LineLength = 0
			conf.Multipart = multipart

			err := EncodeFile(conf, src)
			assert.With(t).That(err).Wraps(ErrInvalidLineLength)

			// Nothing is written for an invalid configuration.
			entries, err := os.ReadDir(outDir)
			assert.With(t).That(err).IsOk()
			assert.With(t).That(len(entries)).IsEqualTo(0)
		})
	}
}

func TestEncodeFile_ZeroMultipartSize(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "file.dat", []byte("x"))
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	conf := encodeConfig(outDir)
	conf.Multipart = true
	conf.MultipartSize = 0

	err := EncodeFile(conf, src)
	assert.With(t).That(err).Wraps(ErrInvalidMultipartSize)

	entries, err := os.ReadDir(outDir)
	assert.With(t).That(err).IsOk()
	assert.With(t).That(len(entries)).IsEqualTo(0)
}

func TestEncodeFile_ZeroMultipartSizeIgnoredForSinglePart(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "file.dat", []byte("x"))
	conf := encodeConfig(dir)
	conf.MultipartSize = 0

	err := EncodeFile(conf, src)

	assert.With(t).That(err).IsOk()
}

func TestEncodeFile_UsesBaseNameOfSourcePath(t *testing.T) {
	srcDir := filepath.Join(t.TempDir(), "nested", "dir")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	src := writeTemp(t, srcDir, "file.dat", []byte("x"))

	err := EncodeFile(encodeConfig(outDir), src)
	assert.With(t).That(err).IsOk()

	ef := parseEncoded(t, readFile(t, filepath.Join(outDir, "file.dat.ync")))
	assert.With(t).That(ef.Header["name"]).IsEqualTo("file.dat")
}

func TestEncodeFile_UsesConfiguredExtension(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "file.dat", []byte("x"))
	conf := encodeConfig(dir)
	conf.Extension = "yenc"

	err := EncodeFile(conf, src)
	assert.With(t).That(err).IsOk()

	_, err = os.Stat(filepath.Join(dir, "file.dat.yenc"))
	assert.With(t).That(err).IsOk()
	_, err = os.Stat(filepath.Join(dir, "file.dat.ync"))
	assert.With(t).That(err).Wraps(fs.ErrNotExist)
}

func TestEncodeFile_WritesToOutputDir(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	src := writeTemp(t, srcDir, "file.dat", []byte("x"))

	err := EncodeFile(encodeConfig(outDir), src)
	assert.With(t).That(err).IsOk()

	_, err = os.Stat(filepath.Join(outDir, "file.dat.ync"))
	assert.With(t).That(err).IsOk()
	_, err = os.Stat(filepath.Join(srcDir, "file.dat.ync"))
	assert.With(t).That(err).Wraps(fs.ErrNotExist)
}

func TestEncodeFile_MissingSourceFile(t *testing.T) {
	dir := t.TempDir()

	err := EncodeFile(encodeConfig(dir), filepath.Join(dir, "does-not-exist"))

	assert.With(t).That(err).Wraps(fs.ErrNotExist)
}

func TestEncodeFile_UnreadableSourceFile(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "secret.bin", []byte("x"))
	if err := os.Chmod(src, 0o000); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(src); err == nil {
		f.Close()
		t.Skip("file permissions are not enforced (running as root?)")
	}

	err := EncodeFile(encodeConfig(dir), src)

	assert.With(t).That(err).Wraps(fs.ErrPermission)
}

func TestEncodeFile_MissingOutputDir(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "file.dat", []byte("x"))

	err := EncodeFile(encodeConfig(filepath.Join(dir, "missing")), src)

	assert.With(t).That(err).Wraps(fs.ErrNotExist)
}

func TestEncodeFile_MissingOutputDirMultipart(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "file.dat", []byte("x"))
	conf := encodeConfig(filepath.Join(dir, "missing"))
	conf.Multipart = true

	err := EncodeFile(conf, src)

	assert.With(t).That(err).Wraps(fs.ErrNotExist)
}

// ---------------------------------------------------------------------------
// EncodeFile: multipart
// ---------------------------------------------------------------------------

// encodeMultipart encodes data as a multipart file and returns the parsed parts
// in order. It fails the test if the expected part files are not produced.
func encodeMultipart(t *testing.T, data []byte, partSize, lineLength uint, expectedNames []string) []encodedFile {
	t.Helper()
	dir := t.TempDir()
	src := writeTemp(t, dir, "data.bin", data)
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	conf := encodeConfig(outDir)
	conf.Multipart = true
	conf.MultipartSize = partSize
	conf.LineLength = lineLength

	if err := EncodeFile(conf, src); err != nil {
		t.Fatalf("EncodeFile: %v", err)
	}

	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.With(t).That(names).IsEqualTo(expectedNames)

	var parts []encodedFile
	for _, name := range expectedNames {
		parts = append(parts, parseEncoded(t, readFile(t, filepath.Join(outDir, name))))
	}
	return parts
}

func TestEncodeFile_MultipartHeadersAndFooters(t *testing.T) {
	data := randomBytes(25) // parts of 10, 10, 5
	parts := encodeMultipart(t, data, 10, 128,
		[]string{"data.bin-1.ync", "data.bin-2.ync", "data.bin-3.ync"})

	ranges := [][2]int{{1, 10}, {11, 20}, {21, 25}}
	for i, p := range parts {
		begin, end := ranges[i][0], ranges[i][1]
		chunk := data[begin-1 : end]

		t.Run(fmt.Sprintf("part%d", i+1), func(t *testing.T) {
			assert.With(t).That(p.Header).IsEqualTo(map[string]string{
				"part":  strconv.Itoa(i + 1),
				"total": "3",
				"line":  "128",
				"size":  "25",
				"name":  "data.bin",
			})
			assert.With(t).That(p.Part).IsEqualTo(map[string]string{
				"begin": strconv.Itoa(begin),
				"end":   strconv.Itoa(end),
			})

			expectedFooter := map[string]string{
				"part":   strconv.Itoa(i + 1),
				"total":  "3",
				"size":   strconv.Itoa(len(chunk)),
				"pcrc32": crcHex(chunk),
			}
			if i == len(parts)-1 {
				expectedFooter["crc32"] = crcHex(data)
			}
			assert.With(t).That(p.Footer).IsEqualTo(expectedFooter)
			assertSameBytes(t, "part data", p.Data, chunk)
		})
	}
}

func TestEncodeFile_MultipartFileSmallerThanPartSize(t *testing.T) {
	data := []byte("hello")
	parts := encodeMultipart(t, data, 1024, 128, []string{"data.bin-1.ync"})

	p := parts[0]
	assert.With(t).That(p.Header["part"]).IsEqualTo("1")
	assert.With(t).That(p.Header["total"]).IsEqualTo("1")
	assert.With(t).That(p.Part["begin"]).IsEqualTo("1")
	assert.With(t).That(p.Part["end"]).IsEqualTo("5")
	assert.With(t).That(p.Footer["pcrc32"]).IsEqualTo(crcHex(data))
	assert.With(t).That(p.Footer["crc32"]).IsEqualTo(crcHex(data))
	assertSameBytes(t, "data", p.Data, data)
}

func TestEncodeFile_MultipartPartNumbersAreZeroPadded(t *testing.T) {
	// 23 bytes in parts of 2 is 12 parts, so numbers are padded to 2 digits.
	data := randomBytes(23)
	var names []string
	for i := 1; i <= 12; i++ {
		names = append(names, fmt.Sprintf("data.bin-%02d.ync", i))
	}

	parts := encodeMultipart(t, data, 2, 128, names)

	assert.With(t).That(len(parts)).IsEqualTo(12)
	assert.With(t).That(parts[11].Header["total"]).IsEqualTo("12")
}

func TestEncodeFile_MultipartPartsReassembleToOriginal(t *testing.T) {
	data := append(allBytes(4), randomBytes(5000)...)
	const partSize = 777
	numParts := (len(data) + partSize - 1) / partSize
	var names []string
	for i := 1; i <= numParts; i++ {
		names = append(names, fmt.Sprintf("data.bin-%d.ync", i))
	}

	parts := encodeMultipart(t, data, partSize, 64, names)

	var reassembled []byte
	for _, p := range parts {
		reassembled = append(reassembled, p.Data...)
	}
	assertSameBytes(t, "reassembled", reassembled, data)
	assert.With(t).That(parts[len(parts)-1].Footer["crc32"]).IsEqualTo(crcHex(data))
}

func TestEncodeFile_MultipartSizeIsExactMultipleOfPartSize(t *testing.T) {
	// 20 bytes in parts of 10 is exactly two parts; no empty third part
	// should be produced.
	data := randomBytes(20)
	parts := encodeMultipart(t, data, 10, 128,
		[]string{"data.bin-1.ync", "data.bin-2.ync"})

	assert.With(t).That(parts[1].Header["total"]).IsEqualTo("2")
	assert.With(t).That(parts[1].Part["begin"]).IsEqualTo("11")
	assert.With(t).That(parts[1].Part["end"]).IsEqualTo("20")
	assert.With(t).That(parts[1].Footer["size"]).IsEqualTo("10")
	assert.With(t).That(parts[1].Footer["pcrc32"]).IsEqualTo(crcHex(data[10:]))
	assert.With(t).That(parts[1].Footer["crc32"]).IsEqualTo(crcHex(data))
	_, hasCrc := parts[0].Footer["crc32"]
	assert.With(t).That(hasCrc).IsFalse()
}

func TestEncodeFile_MultipartPartSizeOfOne(t *testing.T) {
	data := []byte("abc")
	parts := encodeMultipart(t, data, 1, 128,
		[]string{"data.bin-1.ync", "data.bin-2.ync", "data.bin-3.ync"})

	for i, p := range parts {
		assert.With(t).That(p.Part["begin"]).IsEqualTo(strconv.Itoa(i + 1))
		assert.With(t).That(p.Part["end"]).IsEqualTo(strconv.Itoa(i + 1))
		assert.With(t).That(p.Footer["size"]).IsEqualTo("1")
		assertSameBytes(t, "part data", p.Data, data[i:i+1])
	}
}

func TestEncodeFile_MultipartEmptyFile(t *testing.T) {
	parts := encodeMultipart(t, nil, 10, 128, []string{"data.bin-1.ync"})

	p := parts[0]
	assert.With(t).That(p.Header["total"]).IsEqualTo("1")
	assert.With(t).That(p.Header["size"]).IsEqualTo("0")
	assert.With(t).That(p.Footer["size"]).IsEqualTo("0")
	assert.With(t).That(p.Footer["pcrc32"]).IsEqualTo("00000000")
	assert.With(t).That(p.Footer["crc32"]).IsEqualTo("00000000")
	assert.With(t).That(len(p.Lines)).IsEqualTo(0)
}

// ---------------------------------------------------------------------------
// EncodeFile: golden files
// ---------------------------------------------------------------------------

func TestEncodeFile_MatchesGoldenSinglePart(t *testing.T) {
	for _, name := range []string{"random_sm", "random_md"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join("testdata", name, name+".bin")

			err := EncodeFile(encodeConfig(dir), src)
			assert.With(t).That(err).IsOk()

			assertSameBytes(t, name+".bin.ync",
				readFile(t, filepath.Join(dir, name+".bin.ync")),
				readFile(t, filepath.Join("testdata", name, name+".bin.ync")))
		})
	}
}

func TestEncodeFile_MatchesGoldenMultipart(t *testing.T) {
	cases := []struct {
		name     string
		partSize uint
		numParts int
	}{
		{"random_sm", 10000, 3},
		{"random_md", 100000, 6},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join("testdata", c.name, c.name+".bin")
			conf := encodeConfig(dir)
			conf.Multipart = true
			conf.MultipartSize = c.partSize

			err := EncodeFile(conf, src)
			assert.With(t).That(err).IsOk()

			// The golden part files always use three-digit part numbers,
			// while the encoder pads to the number of digits in the part
			// count. Compare contents only.
			format := "%s.bin-%0" + strconv.Itoa(len(strconv.Itoa(c.numParts))) + "d.ync"
			for i := 1; i <= c.numParts; i++ {
				actual := filepath.Join(dir, fmt.Sprintf(format, c.name, i))
				golden := filepath.Join("testdata", c.name, fmt.Sprintf("%s.bin-%03d.ync", c.name, i))
				assertSameBytes(t, filepath.Base(actual), readFile(t, actual), readFile(t, golden))
			}
		})
	}
}

// ---------------------------------------------------------------------------
// EncodeFiles
// ---------------------------------------------------------------------------

func TestEncodeFiles_EncodesEveryFile(t *testing.T) {
	dir := t.TempDir()
	a := writeTemp(t, dir, "a.bin", []byte("aaa"))
	b := writeTemp(t, dir, "b.bin", []byte("bbb"))

	err := EncodeFiles(encodeConfig(dir), []string{a, b})
	assert.With(t).That(err).IsOk()

	for _, name := range []string{"a.bin", "b.bin"} {
		ef := parseEncoded(t, readFile(t, filepath.Join(dir, name+".ync")))
		assert.With(t).That(ef.Header["name"]).IsEqualTo(name)
	}
}

func TestEncodeFiles_NoFiles(t *testing.T) {
	err := EncodeFiles(encodeConfig(t.TempDir()), nil)

	assert.With(t).That(err).IsOk()
}

func TestEncodeFiles_AggregatesErrorsAndContinues(t *testing.T) {
	dir := t.TempDir()
	missing1 := filepath.Join(dir, "missing1.bin")
	missing2 := filepath.Join(dir, "missing2.bin")
	good := writeTemp(t, dir, "good.bin", []byte("good"))

	err := EncodeFiles(encodeConfig(dir), []string{missing1, good, missing2})

	assert.With(t).That(err).Wraps(fs.ErrNotExist)
	assert.With(t).That(strings.Contains(err.Error(), "missing1.bin")).IsTrue()
	assert.With(t).That(strings.Contains(err.Error(), "missing2.bin")).IsTrue()

	// The file between the failures was still encoded.
	_, statErr := os.Stat(filepath.Join(dir, "good.bin.ync"))
	assert.With(t).That(statErr).IsOk()
}

func TestEncodeFile_ForceControlsOverwrite(t *testing.T) {
	for _, multipart := range []bool{false, true} {
		t.Run(fmt.Sprintf("multipart=%v", multipart), func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "src.bin")
			if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
				t.Fatal(err)
			}
			conf := DefaultEncodeConfig()
			conf.OutputDir = dir
			conf.Multipart = multipart

			if err := EncodeFile(conf, src); err != nil {
				t.Fatalf("first encode: %v", err)
			}
			if err := EncodeFile(conf, src); !errors.Is(err, fs.ErrExist) {
				t.Fatalf("second encode without Force: got %v, want fs.ErrExist", err)
			}
			conf.Force = true
			if err := EncodeFile(conf, src); err != nil {
				t.Fatalf("encode with Force: %v", err)
			}
		})
	}
}
