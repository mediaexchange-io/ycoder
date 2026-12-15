[![Tests](https://github.com/mediaexchange-io/ycoder/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/mediaexchange-io/ycoder/actions/workflows/test.yml)
[![Coverage](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/mediaexchange-io/ycoder/badges/coverage.json)](https://github.com/mediaexchange-io/ycoder/actions/workflows/test.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/mediaexchange-io/ycoder.svg)](https://pkg.go.dev/github.com/mediaexchange-io/ycoder)


# go-yenc

`go-yenc` is a yenc encoder and decoder library for Go.

## Specification

yEnc has gone through a few versions. The latest, copied from [yenc.org](http://www.yenc.org/yenc-draft.1.3.txt),
is included included in this repository as [SPEC.txt](SPEC.txt)

## Usage

**Encoding**

```go
yenc.Encode(out io.Writer, in io.Reader, lineLength int, filename string) error
```

`Encode` uses a basic `io.Reader` to access the binary data to be encoded and
an `io.Writer` that receives the encoded inforation.

The `lineLength` parameter determines the length of each encoded line. Per
[version 1.3 of the specification](http://www.yenc.org/yEnc-draft-1.txt), the
line length may be one character longer than this as an escape code cannot
appear in isolation.

`fileName` contains the name of the original file being encoded. As the
function utilizes low-level readers and writers, the name must be provided
separately. The file name is encoded into the `=ybegin` header and is emitted
by the `Decode` function

**Decoding**

```go
yenc.Decode(out io.Writer, in io.Reader) error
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
