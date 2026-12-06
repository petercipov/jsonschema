package jsonschema_test

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// A short number with a huge exponent, like 1e999999, is only 8 characters,
// so the length guard lets it through, yet reading it builds a number of
// about 400 KB and takes tens of milliseconds. Every place that reads a
// number from the value must refuse it instead.
const hugeExponent = "1e999999"

// mostBytesForOneNumber is far above what checking one small number needs,
// and far below the 400 KB that reading a huge exponent costs.
const mostBytesForOneNumber = 64 * 1024

func TestHugeExponentIsRefusedWhereverANumberIsRead(t *testing.T) {
	cases := []struct {
		rule     string
		schema   string
		instance string
	}{
		{"minimum", `{"minimum": 0}`, hugeExponent},
		{"multipleOf", `{"multipleOf": 2}`, hugeExponent},
		{"const", `{"const": 1}`, hugeExponent},
		{"enum", `{"enum": [1, 2]}`, hugeExponent},
		{"uniqueItems on a short array", `{"uniqueItems": true}`, "[1, " + hugeExponent + "]"},
		{"uniqueItems on a long array", `{"uniqueItems": true}`, "[" + distinctNumbers(30) + hugeExponent + "]"},
		{"negative exponent", `{"minimum": 0}`, "1e-999999"},
	}
	for _, tc := range cases {
		t.Run(tc.rule, func(t *testing.T) {
			sch := compileWithMax(t, tc.schema, 0)
			err := sch.Validate(readJSON(t, tc.instance))
			if !hasKind[*kind.LargeNumber](err) {
				t.Fatalf("want a LargeNumber error, got %v", err)
			}
			if used := bytesUsed(func() { _ = sch.Validate(readJSON(t, tc.instance)) }); used > mostBytesForOneNumber {
				t.Fatalf("checking used %d bytes, want at most %d", used, mostBytesForOneNumber)
			}
		})
	}
}

func TestAnExponentUnderTheLimitIsStillRead(t *testing.T) {
	sch := compileWithMax(t, `{"minimum": 0, "const": 1e4096}`, 0)
	if err := sch.Validate(readJSON(t, "1e4096")); err != nil {
		t.Fatalf("want valid, got %v", err)
	}
	if err := sch.Validate(readJSON(t, "1e-4096")); !hasKind[*kind.Const](err) {
		t.Fatalf("want a const error, got %v", err)
	}
}

func TestALongNumberIsRefusedByConstEnumAndUniqueItems(t *testing.T) {
	long := "0." + strings.Repeat("1", 5000)
	for _, schema := range []string{`{"const": 1}`, `{"enum": [1]}`, `{"uniqueItems": true}`} {
		instance := long
		if strings.Contains(schema, "uniqueItems") {
			instance = "[1, " + long + "]"
		}
		err := compileWithMax(t, schema, 0).Validate(readJSON(t, instance))
		if !hasKind[*kind.InvalidNumberLength](err) {
			t.Fatalf("%s: want an InvalidNumberLength error, got %v", schema, err)
		}
	}
}

// Whether a number is whole is told from its text, so type integer needs no
// limit: 1e999999 is a whole number and 1e-999999 is not, and neither is read.
func TestTypeIntegerTellsWholeNumbersFromTheirText(t *testing.T) {
	sch := compileWithMax(t, `{"type": "integer"}`, 0)
	cases := []struct {
		number string
		whole  bool
	}{
		{hugeExponent, true},
		{"1e-999999", false},
		{"0e-999999", true},
		{"-0.0", true},
		{"100e-2", true},
		{"1.50", false},
		{"2.0", true},
		{"12.5E1", true},
		{"125E-2", false},
		{"0.000", true},
		{"1e99999999999999999999", true},
		{"1e-99999999999999999999", false},
		{"0.0e-99999999999999999999", true},
	}
	for _, tc := range cases {
		err := sch.Validate(readJSON(t, tc.number))
		if (err == nil) != tc.whole {
			t.Errorf("%s: whole is %v, want %v (%v)", tc.number, err == nil, tc.whole, err)
		}
		if used := bytesUsed(func() { _ = sch.Validate(readJSON(t, tc.number)) }); used > mostBytesForOneNumber {
			t.Errorf("%s: checking used %d bytes, want at most %d", tc.number, used, mostBytesForOneNumber)
		}
	}
}

// A length or count limit past what an int holds used to wrap: 2^64+1
// became 1. No string, array or object can be that long, so such a limit
// means "no limit" for a most, and "never" for a least.
func TestCountLimitsPastAnIntKeepTheirMeaning(t *testing.T) {
	const huge = "18446744073709551617"
	cases := []struct {
		schema   string
		instance string
		valid    bool
	}{
		{`{"maxLength": ` + huge + `}`, `"abc"`, true},
		{`{"minLength": ` + huge + `}`, `"abc"`, false},
		{`{"maxItems": ` + huge + `}`, `[1, 2]`, true},
		{`{"minItems": ` + huge + `}`, `[1, 2]`, false},
		{`{"maxProperties": ` + huge + `}`, `{"a": 1}`, true},
		{`{"minProperties": ` + huge + `}`, `{"a": 1}`, false},
		{`{"contains": {}, "maxContains": ` + huge + `}`, `[1, 2]`, true},
		{`{"contains": {}, "minContains": ` + huge + `}`, `[1, 2]`, false},
	}
	for _, tc := range cases {
		err := compileWithMax(t, tc.schema, 0).Validate(readJSON(t, tc.instance))
		if (err == nil) != tc.valid {
			t.Errorf("%s with %s: valid is %v, want %v (%v)", tc.schema, tc.instance, err == nil, tc.valid, err)
		}
	}
}

// distinctNumbers writes "0, 1, 2, ..." with n numbers, so an array has more
// than 20 items, which uniqueItems checks by hash, and none repeat.
func distinctNumbers(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%d, ", i)
	}
	return b.String()
}

func readJSON(t *testing.T, text string) any {
	t.Helper()
	v, err := jsonschema.UnmarshalJSON(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func hasKind[T jsonschema.ErrorKind](err error) bool {
	verr, ok := err.(*jsonschema.ValidationError)
	return ok && findErrorByKind[T](verr) != nil
}

// bytesUsed is how many bytes f allocated. The tests run one at a time, so
// little else allocates meanwhile.
func bytesUsed(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// A json.Number built by hand may hold any text. Text that is not a number
// is neither whole nor readable.
func TestANumberTokenThatIsNotANumberIsRefused(t *testing.T) {
	for _, text := range []string{"abc", "1.x", "1e+x", ""} {
		token := json.Number(text)
		if compileWithMax(t, `{"type": "integer"}`, 0).Validate(token) == nil {
			t.Errorf("%q: type integer passed, want an error", text)
		}
		if err := compileWithMax(t, `{"minimum": 0}`, 0).Validate(token); !hasKind[*kind.LargeNumber](err) {
			t.Errorf("%q: want a LargeNumber error, got %v", text, err)
		}
	}
}
