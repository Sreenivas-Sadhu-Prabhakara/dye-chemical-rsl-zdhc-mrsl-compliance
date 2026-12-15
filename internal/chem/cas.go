package chem

import (
	"fmt"
	"strings"
)

// A CAS Registry Number is the only part of this tool's subject matter that can
// be checked without consulting anybody's list: the number carries its own
// check digit, so a transposed or mistyped number can be caught on the spot.
//
// The form is up to seven digits, a hyphen, two digits, a hyphen, and one check
// digit — 7732-18-5. The check digit is the units digit of a weighted sum of
// every preceding digit: the rightmost of them weighted 1, the next 2, and so
// on leftwards.
//
//	7732-18-5    8×1 + 1×2 + 2×3 + 3×4 + 7×5 + 7×6 = 105 → 5 ✓
//
// This matters more here than it looks. A register whose whole purpose is to
// keep a banned substance out of a buyer's order cannot afford to store
// 7723-18-5 when somebody meant 7732-18-5: the transposition is silent, it
// points at a different substance, and every lookup against every restricted
// list afterwards is answering about the wrong chemical. So a number that
// fails its own check digit is a failed entry, not a stored value with a
// warning beside it.

// CASParts is a CAS number taken apart, kept only so the error messages can be
// specific about which part of it was wrong.
type CASParts struct {
	Serial string // the first group, two to seven digits
	Pair   string // the second group, exactly two digits
	Check  int    // the final digit, as given
}

// ParseCAS checks the shape and the check digit and returns the number in its
// canonical form. An empty string is not an error: a dye formulation is a
// mixture and very often has no CAS number of its own, only its components do.
// What that absence means for compliance is decided in status.go, loudly — it
// is never treated as nothing to worry about.
func ParseCAS(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	parts, err := splitCAS(trimmed)
	if err != nil {
		return "", err
	}
	want := CASCheckDigit(parts.Serial + parts.Pair)
	if want != parts.Check {
		return "", fmt.Errorf("%q fails its own check digit: the last digit of a CAS number is worked out from the others and should be %d, not %d — check for a transposed pair of digits, because a CAS number that is one transposition out points at a different substance", trimmed, want, parts.Check)
	}
	return parts.Serial + "-" + parts.Pair + "-" + fmt.Sprint(parts.Check), nil
}

// ValidCAS is ParseCAS without the reason, for the places that only branch.
// An empty string is not valid: there is no number there to be valid.
func ValidCAS(raw string) bool {
	canonical, err := ParseCAS(raw)
	return err == nil && canonical != ""
}

// CASCheckDigit is the arithmetic on its own, over the digits that precede the
// check digit, rightmost weighted 1 and the weight rising leftwards. It is
// exported because it is the one piece of this tool anybody can verify for
// themselves against a number they already know.
func CASCheckDigit(digits string) int {
	sum := 0
	weight := 1
	for i := len(digits) - 1; i >= 0; i-- {
		sum += int(digits[i]-'0') * weight
		weight++
	}
	return sum % 10
}

func splitCAS(raw string) (CASParts, error) {
	groups := strings.Split(raw, "-")
	if len(groups) != 3 {
		return CASParts{}, fmt.Errorf("%q is not a CAS number: it should be digits, a hyphen, two digits, a hyphen and one more digit, as in 7732-18-5", raw)
	}
	for _, g := range groups {
		if !allDigits(g) {
			return CASParts{}, fmt.Errorf("%q is not a CAS number: %q is not digits", raw, g)
		}
	}
	serial, pair, check := groups[0], groups[1], groups[2]
	if len(serial) < 2 || len(serial) > 7 {
		return CASParts{}, fmt.Errorf("%q is not a CAS number: the first group has %d digits and a CAS number has two to seven", raw, len(serial))
	}
	if serial[0] == '0' {
		return CASParts{}, fmt.Errorf("%q is not a CAS number: the first group does not carry a leading zero", raw)
	}
	if len(pair) != 2 {
		return CASParts{}, fmt.Errorf("%q is not a CAS number: the middle group has %d digits and it must have exactly two", raw, len(pair))
	}
	if len(check) != 1 {
		return CASParts{}, fmt.Errorf("%q is not a CAS number: the check digit is one digit, not %d", raw, len(check))
	}
	return CASParts{Serial: serial, Pair: pair, Check: int(check[0] - '0')}, nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
