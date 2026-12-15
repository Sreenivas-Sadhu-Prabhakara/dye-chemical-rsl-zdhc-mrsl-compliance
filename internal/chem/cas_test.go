package chem

import "testing"

// The numbers below are the CAS Registry Numbers of ordinary, unrestricted
// laboratory and household substances — water, table salt, drinking alcohol,
// vinegar, sugar, caustic soda, coffee's stimulant and aspirin. They are used
// here for one reason only: their numbers are widely published, so the check
// digit this tool works out can be compared against the digit the registry
// actually assigned. Nothing in this file asserts that any substance is or is
// not restricted by anybody's list. This tool ships no restricted-substance
// data at all.
var knownGood = []struct {
	cas       string
	substance string
}{
	{"7732-18-5", "water"},
	{"7647-14-5", "sodium chloride"},
	{"64-17-5", "ethanol"},
	{"64-19-7", "acetic acid"},
	{"50-99-7", "glucose"},
	{"1310-73-2", "sodium hydroxide"},
	{"58-08-2", "caffeine"},
	{"50-78-2", "acetylsalicylic acid"},
	{"7664-93-9", "sulfuric acid"},
	{"67-56-1", "methanol"},
}

func TestCheckDigitAgreesWithPublishedNumbers(t *testing.T) {
	for _, c := range knownGood {
		canonical, err := ParseCAS(c.cas)
		if err != nil {
			t.Errorf("%s (%s) was rejected: %v", c.cas, c.substance, err)
			continue
		}
		if canonical != c.cas {
			t.Errorf("%s (%s) came back as %q", c.cas, c.substance, canonical)
		}
	}
}

func TestCheckDigitArithmeticByHand(t *testing.T) {
	// 7732-18-5: 8×1 + 1×2 + 2×3 + 3×4 + 7×5 + 7×6 = 105, units digit 5.
	if got := CASCheckDigit("773218"); got != 5 {
		t.Fatalf("773218 → %d, want 5", got)
	}
	// 50-99-7: 9×1 + 9×2 + 0×3 + 5×4 = 47, units digit 7.
	if got := CASCheckDigit("5099"); got != 7 {
		t.Fatalf("5099 → %d, want 7", got)
	}
	// The weights, read right to left: the units digit counts once.
	if got := CASCheckDigit("10"); got != 2 {
		t.Fatalf("10 → %d, want 2 (0×1 + 1×2)", got)
	}
	// A weighted sum that lands on a multiple of ten gives a check digit of 0,
	// which is a real digit and not a missing one.
	// 505: 5×1 + 0×2 + 5×3 = 20, units digit 0.
	if got := CASCheckDigit("505"); got != 0 {
		t.Fatalf("505 → %d, want 0", got)
	}
}

// A transposition is the failure this check exists for: it produces a
// perfectly well-formed number belonging to some other substance.
func TestTransposedDigitsAreRejected(t *testing.T) {
	for _, bad := range []string{
		"7723-18-5", // water with the middle pair of the serial swapped
		"6417-5",    // a hyphen lost
		"7732-81-5", // the second group swapped
		"4617-5-7",  // digits shuffled across the groups
	} {
		if _, err := ParseCAS(bad); err == nil {
			t.Errorf("%q was accepted and should not have been", bad)
		}
	}
}

func TestWrongCheckDigitIsRejectedWithTheRightOne(t *testing.T) {
	_, err := ParseCAS("7732-18-4")
	if err == nil {
		t.Fatal("7732-18-4 was accepted")
	}
	// The operator is told what the digit should have been, because the usual
	// cause is one mistyped digit and the correct number is right there.
	if !contains(err.Error(), "should be 5") {
		t.Fatalf("the error does not name the expected digit: %v", err)
	}
}

func TestShapeErrors(t *testing.T) {
	cases := map[string]string{
		"":              "", // empty is allowed and is not an error
		"7732-18":       "not a CAS number",
		"7732-18-5-2":   "not a CAS number",
		"77321-8-5":     "exactly two",
		"0732-18-5":     "leading zero",
		"7-18-5":        "two to seven",
		"77321844-18-5": "two to seven",
		"77a2-18-5":     "not digits",
		"7732-1b-5":     "not digits",
		"7732-18-x":     "not digits",
	}
	for raw, want := range cases {
		canonical, err := ParseCAS(raw)
		if want == "" {
			if err != nil || canonical != "" {
				t.Errorf("%q: want empty and no error, got %q / %v", raw, canonical, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%q was accepted", raw)
			continue
		}
		if !contains(err.Error(), want) {
			t.Errorf("%q: error %q does not mention %q", raw, err.Error(), want)
		}
	}
}

func TestSurroundingSpaceIsTrimmed(t *testing.T) {
	canonical, err := ParseCAS("  7732-18-5\t")
	if err != nil || canonical != "7732-18-5" {
		t.Fatalf("got %q / %v", canonical, err)
	}
}

func TestValidCASRejectsEmpty(t *testing.T) {
	// "No number given" is not "a valid number". The difference drives a
	// visible finding later: a chemical with no CAS cannot be matched against
	// any list by identity at all.
	if ValidCAS("") {
		t.Fatal("an empty string was reported as a valid CAS number")
	}
	if !ValidCAS("7732-18-5") {
		t.Fatal("7732-18-5 was reported as invalid")
	}
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
