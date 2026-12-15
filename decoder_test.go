package ycoder

import (
	"bufio"
	"strings"
	"testing"

	"github.com/aegisdesign-io/assert"
)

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
