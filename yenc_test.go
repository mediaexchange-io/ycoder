/*
   Copyright 2021 MediaExchange.io

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/

package yenc

import (
	"bufio"
	"bytes"
	"github.com/mediaexchange-io/assert"
	"io/ioutil"
	"os"
	"strings"
	"testing"
)

func TestEncode(t *testing.T) {
	// receives the encoded output
	var actual bytes.Buffer

	// input to encode
	file, err := os.Open("testdata/testfile.txt")
	if err != nil {
		t.Error(err)
	}

	// encode it
	err = Encode(&actual, file, 128, "testfile.txt")
	if err != nil {
		t.Error(err)
	}

	// Compare to the original
	expected, err := ioutil.ReadFile("testdata/testfile.yenc")
	if err != nil {
		t.Error(err)
	}

	if bytes.Compare(actual.Bytes(), expected) != 0 {
		t.Fatal("actual and expected are different")
	}
}

func TestDecode(t *testing.T) {
	// receives the decoded output
	var actual bytes.Buffer

	// input to decode
	file, err := os.Open("testdata/testfile.ntx")
	if err != nil {
		t.Error(err)
	}

	// decode it
	err = Decode(&actual, file)
	if err != nil {
		t.Error(err)
	}

	// compare to the original
	expected, err := ioutil.ReadFile("testdata/testfile.txt")
	if err != nil {
		t.Error(err)
	}

	if bytes.Compare(actual.Bytes(), expected) != 0 {
		t.Fatal("actual and expected are different")
	}
}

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

// TestIsCritical tests all 256 ASCII codes.
func TestIsCritical(t *testing.T) {
	var tests = []bool{
		true, false, false, false, false, false, false, false, false, true, true, false, false, true, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, true, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, true, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
		false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
	}

	for i, test := range tests {
		assert.With(t).
			That(isCritical(byte(i))).
			IsEqualTo(test)
	}
}
