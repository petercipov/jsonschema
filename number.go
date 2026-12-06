package jsonschema

import (
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// maxNumberTokenLen bounds the character length of a JSON number token that
// is converted to a big.Rat. big.Rat parsing cost is superlinear in the digit
// count, so an oversized attacker-controlled token can force avoidable
// CPU/allocation work. The limit is far larger than any real-world number (the
// largest IEEE-754 double is ~309 digits), so legitimate input is unaffected.
// See issue #261.
const maxNumberTokenLen = 4096

// maxNumberExponent bounds the exponent of a JSON number token that is
// converted to a big.Rat. A short token can still be costly: 1e999999 is 8
// characters, yet reading it builds a number of about 400 KB and takes tens of
// milliseconds. The limit is far beyond the largest IEEE-754 double (about
// 1e308), and reading a number at the limit costs microseconds.
const maxNumberExponent = 4096

// ReadNumber reads a number from a value being checked, the way the
// library's own rules read one: a json.Number, or a Go number. It refuses a
// json.Number too long to read, or with an exponent too large, before doing
// any costly work: the error is a *kind.InvalidNumberLength or a
// *kind.LargeNumber. A plug-in, such as a format, uses it so it never needs
// its own copy of the limits.
func ReadNumber(v any) (*big.Rat, ErrorKind) {
	return readNumber(v)
}

// readNumber turns a number from the value being checked into a big.Rat. It
// refuses a json.Number token too long or with too large an exponent, before
// doing any costly work. Every place that reads a number from the value goes
// through it, so no rule can skip the limits.
func readNumber(v any) (*big.Rat, ErrorKind) {
	if token, ok := v.(json.Number); ok {
		if len(token) > maxNumberTokenLen {
			return nil, &kind.InvalidNumberLength{Len: len(token), Limit: maxNumberTokenLen}
		}
		if exp, ok := exponent(string(token)); !ok || exp > maxNumberExponent || exp < -maxNumberExponent {
			return nil, &kind.LargeNumber{Value: v}
		}
	}
	num, ok := new(big.Rat).SetString(fmt.Sprint(v))
	if !ok {
		return nil, &kind.LargeNumber{Value: v}
	}
	return num, nil
}

// exponent returns the exponent written in a number token, 0 when it has
// none. ok is false when the exponent does not fit in an int.
func exponent(token string) (exp int, ok bool) {
	i := strings.IndexAny(token, "eE")
	if i < 0 {
		return 0, true
	}
	exp, err := strconv.Atoi(token[i+1:])
	return exp, err == nil
}

// isWholeNumber tells from the text of a number token alone whether it is a
// whole number, so a huge exponent costs nothing. The value is digits times
// ten to the power of (exponent - fraction length); it is whole when that
// power, plus the zeros the digits end with, is not negative.
func isWholeNumber(token string) bool {
	mantissa, expText := token, "0"
	if i := strings.IndexAny(token, "eE"); i >= 0 {
		mantissa, expText = token[:i], token[i+1:]
	}
	mantissa = strings.TrimPrefix(mantissa, "-")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	if !allDigits(whole) || (fraction != "" && !allDigits(fraction)) || !allDigits(strings.TrimLeft(expText, "+-")) {
		return false
	}
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return true // zero, with any exponent
	}
	trailingZeros := len(digits) - len(strings.TrimRight(digits, "0"))
	exp, err := strconv.Atoi(expText)
	if err != nil {
		// Past what an int holds: a huge positive exponent makes any
		// digits whole, a huge negative one leaves a fraction.
		return !strings.HasPrefix(expText, "-")
	}
	return exp >= len(fraction)-trailingZeros
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
