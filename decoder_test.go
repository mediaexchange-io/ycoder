package ycoder

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aegisdesign-io/assert"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// randomFixtures names the golden fixture sets under testdata.
var randomFixtures = []string{"random_sm", "random_md", "random_lg"}

// lfsPointerPrefix starts every Git LFS pointer file.
var lfsPointerPrefix = []byte("version https://git-lfs.github.com/spec/v1")

// fixture describes one testdata/random_* set: the original binary and its
// single-part and multipart yEnc encodings.
type fixture struct {
	Name     string   // e.g. "random_sm"
	Dir      string   // e.g. "testdata/random_sm"
	BinName  string   // e.g. "random_sm.bin", the name inside the =ybegin line
	Bin      string   // path to the original binary
	Single   string   // path to the single-part encoding
	Parts    []string // paths to the multipart encodings, in part order
	Original []byte   // contents of Bin
}

// loadFixture loads the named fixture set, skipping the test if its files are
// still Git LFS pointers (testdata/random_lg is not fetched in CI).
func loadFixture(t *testing.T, name string) fixture {
	t.Helper()
	dir := filepath.Join("testdata", name)
	f := fixture{
		Name:    name,
		Dir:     dir,
		BinName: name + ".bin",
		Bin:     filepath.Join(dir, name+".bin"),
		Single:  filepath.Join(dir, name+".bin.ync"),
	}

	parts, err := filepath.Glob(filepath.Join(dir, name+".bin-*.ync"))
	if err != nil {
		t.Fatalf("listing parts of %s: %v", name, err)
	}
	slices.Sort(parts)
	if len(parts) == 0 {
		t.Fatalf("no part files found for %s", name)
	}
	f.Parts = parts

	for _, path := range append([]string{f.Bin, f.Single}, f.Parts...) {
		if isLFSPointer(t, path) {
			t.Skipf("%s is a Git LFS pointer; run `git lfs pull --include=%q` to test it",
				path, dir+"/*")
		}
	}

	f.Original = readFile(t, f.Bin)
	return f
}

// isLFSPointer reports whether the file at path is an un-fetched LFS pointer.
func isLFSPointer(t *testing.T, path string) bool {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("opening %s: %v", path, err)
	}
	defer file.Close()
	head := make([]byte, len(lfsPointerPrefix))
	n, _ := file.Read(head)
	return bytes.Equal(head[:n], lfsPointerPrefix)
}

// decodeConfig returns the default configuration writing into dir.
func decodeConfig(dir string) DecodeConfig {
	conf := DefaultDecodeConfig()
	conf.OutputDir = dir
	return conf
}

// eachFixture runs fn as a subtest for every testdata/random_* set.
func eachFixture(t *testing.T, fn func(t *testing.T, f fixture)) {
	for _, name := range randomFixtures {
		t.Run(name, func(t *testing.T) {
			fn(t, loadFixture(t, name))
		})
	}
}

// yencLines builds an encoded file from lines, joining them with CRLF.
func yencLines(lines ...string) []byte {
	return []byte(strings.Join(lines, "\r\n") + "\r\n")
}

// ---------------------------------------------------------------------------
// ReadLine
// ---------------------------------------------------------------------------

func TestReadLine_With_CRLF(t *testing.T) {
	line := "test\r\n"
	reader := strings.NewReader(line)
	buffer := bufio.NewReader(reader)

	expected := []byte{'t', 'e', 's', 't'}
	actual, err := ReadLine(buffer)

	assert.With(t).
		That(err).
		IsOk()
	assert.With(t).
		That(actual).
		IsEqualTo(expected)
}

func TestReadLine_With_LF(t *testing.T) {
	line := "test\n"
	reader := strings.NewReader(line)
	buffer := bufio.NewReader(reader)

	expected := []byte{'t', 'e', 's', 't'}
	actual, err := ReadLine(buffer)

	assert.With(t).
		That(err).
		IsOk()
	assert.With(t).
		That(actual).
		IsEqualTo(expected)
}

// ---------------------------------------------------------------------------
// DefaultDecodeConfig
// ---------------------------------------------------------------------------

func TestDefaultDecodeConfig(t *testing.T) {
	expected := DecodeConfig{
		Delete:    false,
		Force:     false,
		Keep:      true,
		OutputDir: ".",
	}

	assert.With(t).
		That(DefaultDecodeConfig()).
		IsEqualTo(expected)
}

// ---------------------------------------------------------------------------
// ParseMarkerLine
// ---------------------------------------------------------------------------

func TestParseMarkerLine(t *testing.T) {
	cases := []struct {
		name     string
		line     string
		expected map[string]string
	}{
		{
			name:     "empty",
			line:     "",
			expected: map[string]string{},
		},
		{
			name:     "whitespace only",
			line:     "   ",
			expected: map[string]string{},
		},
		{
			name: "single part begin",
			line: " line=128 size=28657 name=random_sm.bin",
			expected: map[string]string{
				"line": "128", "size": "28657", "name": "random_sm.bin",
			},
		},
		{
			name: "multipart begin",
			line: " part=1 total=3 line=128 size=28657 name=random_sm.bin",
			expected: map[string]string{
				"part": "1", "total": "3", "line": "128", "size": "28657", "name": "random_sm.bin",
			},
		},
		{
			name:     "part",
			line:     " begin=10001 end=20000",
			expected: map[string]string{"begin": "10001", "end": "20000"},
		},
		{
			name: "multipart end",
			line: " part=3 total=3 size=8657 pcrc32=4BCB30F1 crc32=449EC0A2",
			expected: map[string]string{
				"part": "3", "total": "3", "size": "8657", "pcrc32": "4BCB30F1", "crc32": "449EC0A2",
			},
		},
		{
			name:     "name containing spaces",
			line:     " size=1 name=my holiday photo.jpg",
			expected: map[string]string{"size": "1", "name": "my holiday photo.jpg"},
		},
		{
			name:     "name containing equals signs",
			line:     " size=1 name=a=b c=d.txt",
			expected: map[string]string{"size": "1", "name": "a=b c=d.txt"},
		},
		{
			name:     "name with trailing whitespace",
			line:     " size=1 name=file.bin  \t",
			expected: map[string]string{"size": "1", "name": "file.bin"},
		},
		{
			name:     "extra whitespace between pairs",
			line:     "  line=128    size=10   name=x",
			expected: map[string]string{"line": "128", "size": "10", "name": "x"},
		},
		{
			name:     "empty value",
			line:     " size= name=x",
			expected: map[string]string{"size": "", "name": "x"},
		},
		{
			name:     "trailing token without equals is ignored",
			line:     " size=10 garbage",
			expected: map[string]string{"size": "10"},
		},
		{
			name:     "later duplicate key wins",
			line:     " size=1 size=2",
			expected: map[string]string{"size": "2"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.With(t).
				That(ParseMarkerLine(c.line)).
				IsEqualTo(c.expected)
		})
	}
}

func TestParseMarkerLine_FixtureHeaders(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		single := readFile(t, f.Single)
		firstLine, _, _ := bytes.Cut(single, []byte("\r\n"))
		after, found := strings.CutPrefix(string(firstLine), Ybegin)
		assert.With(t).That(found).IsTrue()

		fields := ParseMarkerLine(after)
		assert.With(t).That(fields["name"]).IsEqualTo(f.BinName)
		assert.With(t).That(fields["size"]).IsEqualTo(fmt.Sprint(len(f.Original)))
		assert.With(t).That(fields["line"]).IsEqualTo("128")
	})
}

// ---------------------------------------------------------------------------
// DecodeFile: golden files
// ---------------------------------------------------------------------------

func TestDecodeFile_SinglePartMatchesOriginal(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		dir := t.TempDir()

		err := DecodeFile(decodeConfig(dir), f.Single)
		assert.With(t).That(err).IsOk()

		assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), f.Original)
	})
}

func TestDecodeFile_MultipartInOrderMatchesOriginal(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		dir := t.TempDir()
		conf := decodeConfig(dir)

		for _, part := range f.Parts {
			err := DecodeFile(conf, part)
			assert.With(t).That(err).IsOk()
		}

		assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), f.Original)
	})
}

func TestDecodeFile_MultipartOutOfOrderWithForceMatchesOriginal(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		dir := t.TempDir()
		conf := decodeConfig(dir)
		conf.Force = true

		for _, part := range slices.Backward(f.Parts) {
			err := DecodeFile(conf, part)
			assert.With(t).That(err).IsOk()
		}

		assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), f.Original)
	})
}

func TestDecodeFile_SinglePartOfMultipartFillsOnlyItsRange(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		// Decode only the second part: the output must be full size, with
		// the part's range filled in and everything else left as zeroes.
		part := f.Parts[1]
		lines := bytes.SplitN(readFile(t, part), []byte("\r\n"), 3)
		after, _ := strings.CutPrefix(string(lines[1]), Ypart)
		fields := ParseMarkerLine(after)
		var begin, end int
		if _, err := fmt.Sscan(fields["begin"], &begin); err != nil {
			t.Fatalf("parsing begin: %v", err)
		}
		if _, err := fmt.Sscan(fields["end"], &end); err != nil {
			t.Fatalf("parsing end: %v", err)
		}

		dir := t.TempDir()
		err := DecodeFile(decodeConfig(dir), part)
		assert.With(t).That(err).IsOk()

		expected := make([]byte, len(f.Original))
		copy(expected[begin-1:end], f.Original[begin-1:end])
		assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), expected)
	})
}

func TestDecodeFile_LFLineEndings(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		// CR and LF are always escaped in the data, so every CRLF in the
		// file is a line terminator and can be safely rewritten as LF.
		dir := t.TempDir()
		src := writeTemp(t, dir, "lf.ync",
			bytes.ReplaceAll(readFile(t, f.Single), []byte("\r\n"), []byte("\n")))
		outDir := filepath.Join(dir, "out")
		if err := os.Mkdir(outDir, 0o755); err != nil {
			t.Fatal(err)
		}

		err := DecodeFile(decodeConfig(outDir), src)
		assert.With(t).That(err).IsOk()

		assertSameBytes(t, f.BinName, readFile(t, filepath.Join(outDir, f.BinName)), f.Original)
	})
}

func TestDecodeFile_IgnoresLinesBeforeYbeginAndAfterYend(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		dir := t.TempDir()
		var data []byte
		data = append(data, yencLines(
			"From: someone@example.com",
			"Subject: random data",
			"",
			"some text that is not yEnc data",
		)...)
		data = append(data, readFile(t, f.Single)...)
		data = append(data, yencLines("-- ", "signature")...)
		src := writeTemp(t, dir, "wrapped.ync", data)
		outDir := filepath.Join(dir, "out")
		if err := os.Mkdir(outDir, 0o755); err != nil {
			t.Fatal(err)
		}

		err := DecodeFile(decodeConfig(outDir), src)
		assert.With(t).That(err).IsOk()

		assertSameBytes(t, f.BinName, readFile(t, filepath.Join(outDir, f.BinName)), f.Original)
	})
}

// ---------------------------------------------------------------------------
// DecodeFile: data decoding
// ---------------------------------------------------------------------------

func TestDecodeFile_DecodesPlainAndEscapedBytes(t *testing.T) {
	dir := t.TempDir()
	// Plain:    'k' (107) - 42 = 'A' (65)
	// Wrapped:  '*' (42)  - 42 = 0x00 and 0x29 (41) + 256 - 42 = 0xFF
	// Escaped:  =@ -> 0x40 - 106 = 0xD6 (encodes to NUL)
	//           =J -> 0x4A - 106 = 0xE0 (encodes to LF)
	//           =M -> 0x4D - 106 = 0xE3 (encodes to CR)
	//           =} -> 0x7D - 106 = 0x13 (encodes to '=')
	//           =` -> 0x60 - 106 = 0xF6 (encodes to Space)
	//           =I -> 0x49 - 106 = 0xDF (encodes to Tab)
	//           =n -> 0x6E - 106 = 0x04 (encodes to '.')
	src := writeTemp(t, dir, "in.ync", yencLines(
		"=ybegin line=128 size=11 name=out.bin",
		"k*)=@=J=M",
		"=}=`=I=n",
		"=yend size=11",
	))
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := DecodeFile(decodeConfig(outDir), src)
	assert.With(t).That(err).IsOk()

	expected := []byte{'A', 0x00, 0xFF, 0xD6, 0xE0, 0xE3, 0x13, 0xF6, 0xDF, 0x04}
	// size=11 but only 10 bytes of data: the file is padded to the declared size.
	expected = append(expected, 0x00)
	assert.With(t).
		That(readFile(t, filepath.Join(outDir, "out.bin"))).
		IsEqualTo(expected)
}

func TestDecodeFile_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "in.ync", yencLines(
		"=ybegin line=128 size=0 name=empty.bin",
		"=yend size=0 crc32=00000000",
	))
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := DecodeFile(decodeConfig(outDir), src)
	assert.With(t).That(err).IsOk()

	assert.With(t).
		That(readFile(t, filepath.Join(outDir, "empty.bin"))).
		IsEmpty()
}

func TestDecodeFile_NameWithSpaces(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "in.ync", yencLines(
		"=ybegin line=128 size=2 name=my file.bin",
		"kl",
		"=yend size=2",
	))
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := DecodeFile(decodeConfig(outDir), src)
	assert.With(t).That(err).IsOk()

	assert.With(t).
		That(string(readFile(t, filepath.Join(outDir, "my file.bin")))).
		IsEqualTo("AB")
}

func TestDecodeFile_RoundTripsAllByteValues(t *testing.T) {
	dir := t.TempDir()
	data := allBytes(4)
	src := writeTemp(t, dir, "all.bin", data)

	err := EncodeFile(encodeConfig(dir), src)
	assert.With(t).That(err).IsOk()

	assertSameBytes(t, "all.bin", decodeFile(t, filepath.Join(dir, "all.bin.ync"), "all.bin"), data)
}

func TestDecodeFile_LineTooLong(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "in.ync", yencLines(
		"=ybegin line=128 size=1 name=out.bin",
		strings.Repeat("k", bufio.MaxScanTokenSize+1),
		"=yend size=1",
	))
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	err := DecodeFile(decodeConfig(outDir), src)

	assert.With(t).That(err).Wraps(bufio.ErrTooLong)
}

// ---------------------------------------------------------------------------
// DecodeFile: Force
// ---------------------------------------------------------------------------

func TestDecodeFile_SinglePartRefusesToOverwriteWithoutForce(t *testing.T) {
	f := loadFixture(t, "random_sm")
	dir := t.TempDir()
	existing := writeTemp(t, dir, f.BinName, []byte("do not touch"))

	err := DecodeFile(decodeConfig(dir), f.Single)

	assert.With(t).That(err).Wraps(fs.ErrExist)
	assertSameBytes(t, f.BinName, readFile(t, existing), []byte("do not touch"))
}

func TestDecodeFile_SinglePartOverwritesWithForce(t *testing.T) {
	f := loadFixture(t, "random_sm")
	dir := t.TempDir()
	// The existing file is larger than the decoded one, so it must be truncated.
	writeTemp(t, dir, f.BinName, bytes.Repeat([]byte{0xAA}, len(f.Original)*2))
	conf := decodeConfig(dir)
	conf.Force = true

	err := DecodeFile(conf, f.Single)
	assert.With(t).That(err).IsOk()

	assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), f.Original)
}

func TestDecodeFile_FirstPartRefusesToOverwriteWithoutForce(t *testing.T) {
	f := loadFixture(t, "random_sm")
	dir := t.TempDir()
	existing := writeTemp(t, dir, f.BinName, []byte("do not touch"))

	err := DecodeFile(decodeConfig(dir), f.Parts[0])

	assert.With(t).That(err).Wraps(fs.ErrExist)
	assertSameBytes(t, f.BinName, readFile(t, existing), []byte("do not touch"))
}

func TestDecodeFile_LaterPartsWriteIntoExistingFileWithoutForce(t *testing.T) {
	f := loadFixture(t, "random_sm")
	dir := t.TempDir()
	conf := decodeConfig(dir)

	err := DecodeFile(conf, f.Parts[0])
	assert.With(t).That(err).IsOk()

	// Decoding part 1 a second time is refused...
	err = DecodeFile(conf, f.Parts[0])
	assert.With(t).That(err).Wraps(fs.ErrExist)

	// ...but the remaining parts are written into the file part 1 created.
	for _, part := range f.Parts[1:] {
		err = DecodeFile(conf, part)
		assert.With(t).That(err).IsOk()
	}

	assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), f.Original)
}

// ---------------------------------------------------------------------------
// DecodeFile: errors
// ---------------------------------------------------------------------------

func TestDecodeFile_MissingInputFile(t *testing.T) {
	dir := t.TempDir()

	err := DecodeFile(decodeConfig(dir), filepath.Join(dir, "missing.ync"))

	assert.With(t).That(err).Wraps(fs.ErrNotExist)
}

func TestDecodeFile_MissingOutputDir(t *testing.T) {
	f := loadFixture(t, "random_sm")

	err := DecodeFile(decodeConfig(filepath.Join(t.TempDir(), "missing")), f.Single)

	assert.With(t).That(err).Wraps(fs.ErrNotExist)
}

func TestDecodeFile_MalformedHeaders(t *testing.T) {
	cases := []struct {
		name     string
		lines    []string
		contains string
	}{
		{
			name:     "no ybegin line",
			lines:    []string{"just some text", "kl"},
			contains: "Name not found",
		},
		{
			name:     "empty file",
			lines:    nil,
			contains: "Name not found",
		},
		{
			name:     "ybegin without name",
			lines:    []string{"=ybegin line=128 size=2", "kl", "=yend size=2"},
			contains: "Name not found",
		},
		{
			name:     "ybegin without size",
			lines:    []string{"=ybegin line=128 name=out.bin", "kl", "=yend size=2"},
			contains: "Size not found",
		},
		{
			name:     "non-numeric size",
			lines:    []string{"=ybegin line=128 size=big name=out.bin", "kl", "=yend size=2"},
			contains: `parsing "big"`,
		},
		{
			name:     "multipart without ypart line",
			lines:    []string{"=ybegin part=1 total=2 line=128 size=4 name=out.bin"},
			contains: "Part not found",
		},
		{
			name: "multipart with data where ypart line belongs",
			lines: []string{
				"=ybegin part=1 total=2 line=128 size=4 name=out.bin",
				"kl",
				"=yend part=1 total=2 size=2",
			},
			contains: "Part not found",
		},
		{
			name: "ypart without begin",
			lines: []string{
				"=ybegin part=1 total=2 line=128 size=4 name=out.bin",
				"=ypart end=2",
				"kl",
				"=yend part=1 total=2 size=2",
			},
			contains: "Begin not found",
		},
		{
			name: "ypart with non-numeric begin",
			lines: []string{
				"=ybegin part=1 total=2 line=128 size=4 name=out.bin",
				"=ypart begin=one end=2",
				"kl",
				"=yend part=1 total=2 size=2",
			},
			contains: `parsing "one"`,
		},
		{
			name: "ypart with begin of zero",
			lines: []string{
				"=ybegin part=1 total=2 line=128 size=4 name=out.bin",
				"=ypart begin=0 end=2",
				"kl",
				"=yend part=1 total=2 size=2",
			},
			contains: "invalid argument",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			var data []byte
			if c.lines != nil {
				data = yencLines(c.lines...)
			}
			src := writeTemp(t, dir, "in.ync", data)
			outDir := filepath.Join(dir, "out")
			if err := os.Mkdir(outDir, 0o755); err != nil {
				t.Fatal(err)
			}

			err := DecodeFile(decodeConfig(outDir), src)

			assert.With(t).That(err).IsError()
			if err != nil && !strings.Contains(err.Error(), c.contains) {
				t.Errorf("error %q does not contain %q", err, c.contains)
			}
		})
	}
}

func TestDecodeFile_ErrorNamesInputFile(t *testing.T) {
	dir := t.TempDir()
	src := writeTemp(t, dir, "nameless.ync", yencLines("=ybegin line=128 size=2", "kl", "=yend size=2"))

	err := DecodeFile(decodeConfig(dir), src)

	if err == nil {
		t.Fatal("expected an error")
	}
	assert.With(t).That(strings.Contains(err.Error(), src)).IsTrue()
}

// ---------------------------------------------------------------------------
// DecodeFiles
// ---------------------------------------------------------------------------

func TestDecodeFiles_DecodesEveryFixture(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		dir := t.TempDir()

		err := DecodeFiles(decodeConfig(dir), []string{f.Single})
		assert.With(t).That(err).IsOk()

		assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), f.Original)
	})
}

func TestDecodeFiles_DecodesAllPartsOfMultipart(t *testing.T) {
	eachFixture(t, func(t *testing.T, f fixture) {
		dir := t.TempDir()

		err := DecodeFiles(decodeConfig(dir), f.Parts)
		assert.With(t).That(err).IsOk()

		assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), f.Original)
	})
}

func TestDecodeFiles_DecodesSeveralFiles(t *testing.T) {
	sm := loadFixture(t, "random_sm")
	md := loadFixture(t, "random_md")
	dir := t.TempDir()

	err := DecodeFiles(decodeConfig(dir), []string{sm.Single, md.Single})
	assert.With(t).That(err).IsOk()

	assertSameBytes(t, sm.BinName, readFile(t, filepath.Join(dir, sm.BinName)), sm.Original)
	assertSameBytes(t, md.BinName, readFile(t, filepath.Join(dir, md.BinName)), md.Original)
}

func TestDecodeFiles_NoFiles(t *testing.T) {
	err := DecodeFiles(decodeConfig(t.TempDir()), nil)

	assert.With(t).That(err).IsOk()
}

func TestDecodeFiles_AggregatesErrorsAndContinues(t *testing.T) {
	f := loadFixture(t, "random_sm")
	dir := t.TempDir()
	missing1 := filepath.Join(dir, "missing1.ync")
	missing2 := filepath.Join(dir, "missing2.ync")

	err := DecodeFiles(decodeConfig(dir), []string{missing1, f.Single, missing2})

	assert.With(t).That(err).Wraps(fs.ErrNotExist)
	assert.With(t).That(strings.Contains(err.Error(), "missing1.ync")).IsTrue()
	assert.With(t).That(strings.Contains(err.Error(), "missing2.ync")).IsTrue()

	// The file between the failures was still decoded.
	assertSameBytes(t, f.BinName, readFile(t, filepath.Join(dir, f.BinName)), f.Original)
}
