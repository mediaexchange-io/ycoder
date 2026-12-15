[![Tests](https://github.com/mediaexchange-io/ycoder/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/mediaexchange-io/ycoder/actions/workflows/test.yml)
[![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/mediaexchange-io/ycoder/badges/coverage.json)](https://github.com/mediaexchange-io/ycoder/actions/workflows/test.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mediaexchange-io/ycoder.svg)](https://pkg.go.dev/github.com/mediaexchange-io/ycoder)


# ycoder

`ycoder` is a yenc encoder and decoder library for Go.

## Specification

yEnc has gone through a few versions. The latest, copied from [yenc.org](http://www.yenc.org/yenc-draft.1.3.txt),
is included in this repository as [SPEC.txt](SPEC.txt)

## Usage

**Encoding**

Install the package with:

```sh
go get github.com/mediaexchange-io/ycoder
```

Files are encoded with an `EncodeConfig`. Start from the defaults and change
what you need:

```go
conf := ycoder.DefaultEncodeConfig()
conf.OutputDir = "out"

// Encode one file...
err := ycoder.EncodeFile(conf, "photo.jpg")

// ...or several. Every file is attempted, and any errors are returned
// together (via errors.Join).
err = ycoder.EncodeFiles(conf, []string{"a.bin", "b.bin"})
```

| Field           | Default      | Meaning                                                   |
|-----------------|--------------|-----------------------------------------------------------|
| `Extension`     | `"ync"`      | Extension appended to each output file name.              |
| `Force`         | `false`      | Overwrite existing output files. When `false`, encoding fails with an error wrapping `fs.ErrExist` if an output file already exists. |
| `LineLength`    | `128`        | Encoded characters per line. Must be greater than zero.   |
| `Multipart`     | `false`      | Split the output into multiple parts.                     |
| `MultipartSize` | `620 * 1024` | Bytes of source data per part. Must be greater than zero when `Multipart` is set. |
| `OutputDir`     | `"."`        | Directory the encoded files are written to.               |

A zero `LineLength`, or a zero `MultipartSize` with `Multipart` enabled,
returns `ErrInvalidLineLength` or `ErrInvalidMultipartSize`.

*Single-part output* is written to `<name>.<ext>` with a
`=ybegin line=… size=… name=…` header and a `=yend size=… crc32=…` trailer.

*Multipart output* is written to `<name>-<NN>.<ext>`, where the part number is
zero-padded to the width of the part count (e.g. `-01` … `-12`). Each part has
`=ybegin part=… total=…`, `=ypart begin=… end=…` (1-based, inclusive) and
`=yend part=… total=… size=… pcrc32=…` lines; the final part's `=yend` also
carries the whole-file `crc32`. A file that is an exact multiple of the part
size gets no empty trailing part, and an empty file produces a single empty part.

Lines may be one character longer than `LineLength`, because an escape
character cannot end a line on its own (see "Encoding Technique" in the spec).
NUL, LF, CR and `=` are always escaped; tab, space and `.` are escaped at the
start of a line, and tab and space at the end. Lines end with CRLF.

For lower-level use, `EncodePart` encodes raw data from any `io.Reader` without
headers or trailers and returns the CRC32 of the bytes it consumed:

```go
crc, err := ycoder.EncodePart(out io.Writer, in io.Reader, lineLength uint, maxSize uint)
```

**Command line**

`cmd/yencode` wraps the encoder with flags modelled on the original `yencode`:

```sh
go install github.com/mediaexchange-io/ycoder/cmd/yencode@latest
yencode [-e EXT] [-f] [-l LEN] [-m[=SIZE]] [-o DIR] FILE...
```

`-m` on its own splits the output into 620 KiB parts. To choose another size,
attach it with `=`, as in `-m=500000` or `--multipart=500000`. A size given
after a space is read as a file name. Without `-f`, `yencode` stops with an
error instead of overwriting an existing output file.

**Decoding**

```go
ycoder.Decode(out io.Writer, in io.Reader) error
```

The current implementation of `Decode` currently handles only single-part
files. There are several improvements to the code underway.

Similar to `Encode`, `Decode` accepts a basic `io.Reader` which supplies the
encoded data and a basic `io.Writer` which receives the decoded infomration.

## Contributing

 1.  Fork it
 2.  Create a feature branch (`git checkout -b new-feature`)
 3.  Commit changes (`git commit -am "Added new feature xyz"`)
 4.  Push the branch (`git push origin new-feature`)
 5.  Create a new pull request.

## Maintainers

* [MediaExchange.io](http://github.com/mediaexchange-io)

## License

    Copyright 2020 MediaExchange.io
     
    Licensed under the Apache License, Version 2.0 (the "License");
    you may not use this file except in compliance with the License.
    You may obtain a copy of the License at
    
        http://www.apache.org/licenses/LICENSE-2.0
    
    Unless required by applicable law or agreed to in writing, software
    distributed under the License is distributed on an "AS IS" BASIS,
    WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
    See the License for the specific language governing permissions and
    limitations under the License.
