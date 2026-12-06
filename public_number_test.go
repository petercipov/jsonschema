package jsonschema_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// A plug-in, such as a format, reads a number the same guarded way the
// library's own rules do, so it never has to copy the limits.

func TestReadNumberReadsAWrittenNumber(t *testing.T) {
	cases := map[string]string{"5": "5", "-2.5": "-5/2", "9.2e18": "9200000000000000000", "1e-3": "1/1000"}
	for written, want := range cases {
		num, k := jsonschema.ReadNumber(json.Number(written))
		if k != nil {
			t.Fatalf("%s: want a number, got %v", written, k)
		}
		if got := num.RatString(); got != want {
			t.Fatalf("%s: want %s, got %s", written, want, got)
		}
	}
}

func TestReadNumberReadsGoNumbers(t *testing.T) {
	num, k := jsonschema.ReadNumber(3)
	if k != nil || num.RatString() != "3" {
		t.Fatalf("want 3, got %v %v", num, k)
	}
}

func TestReadNumberRefusesATokenTooLongToRead(t *testing.T) {
	_, k := jsonschema.ReadNumber(json.Number(strings.Repeat("1", 5000)))
	if _, ok := k.(*kind.InvalidNumberLength); !ok {
		t.Fatalf("want an InvalidNumberLength error, got %v", k)
	}
}

func TestReadNumberRefusesAHugeExponentBeforeReadingIt(t *testing.T) {
	var k jsonschema.ErrorKind
	if used := bytesUsed(func() { _, k = jsonschema.ReadNumber(json.Number(hugeExponent)) }); used > mostBytesForOneNumber {
		t.Fatalf("reading used %d bytes, want at most %d", used, mostBytesForOneNumber)
	}
	if _, ok := k.(*kind.LargeNumber); !ok {
		t.Fatalf("want a LargeNumber error, got %v", k)
	}
}
