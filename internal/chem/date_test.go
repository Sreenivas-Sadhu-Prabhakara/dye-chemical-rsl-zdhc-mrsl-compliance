package chem

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDateRejectsImpossibleDays(t *testing.T) {
	for _, bad := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "2026-00-10", "31-03-2027", "2026/03/31", "today"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("%q was accepted as a date", bad)
		}
	}
	if d, err := ParseDate("2028-02-29"); err != nil || d.Day != 29 {
		t.Errorf("2028-02-29 is a real leap day: %v / %v", d, err)
	}
}

func TestEmptyDateIsNotRecordedRatherThanAnError(t *testing.T) {
	d, err := ParseDate("   ")
	if err != nil {
		t.Fatalf("an empty date should not be an error: %v", err)
	}
	if !d.Zero() || d.String() != "" {
		t.Fatalf("empty parsed to %v", d)
	}
}

func TestDaysBetweenCrossesALeapFebruary(t *testing.T) {
	from := MustParseDate("2028-02-01")
	to := MustParseDate("2028-03-01")
	if got := DaysBetween(from, to); got != 29 {
		t.Fatalf("February 2028 counted %d days, want 29", got)
	}
	if got := DaysBetween(to, from); got != -29 {
		t.Fatalf("backwards count was %d, want -29", got)
	}
}

func TestDaysBetweenWithAnUnrecordedDateIsZeroNotAGuess(t *testing.T) {
	if got := DaysBetween(Date{}, MustParseDate("2027-01-01")); got != 0 {
		t.Fatalf("got %d", got)
	}
}

func TestAddDaysLeavesAnUnrecordedDateAlone(t *testing.T) {
	if got := AddDays(Date{}, 30); !got.Zero() {
		t.Fatalf("adding days to an unrecorded date produced %v", got)
	}
	if got := AddDays(MustParseDate("2026-12-31"), 1); got != NewDate(2027, time.January, 1) {
		t.Fatalf("got %v", got)
	}
}

func TestDateRoundTripsThroughJSONAsAnISOString(t *testing.T) {
	type holder struct {
		Expires Date `json:"expires"`
	}
	raw, err := json.Marshal(holder{Expires: MustParseDate("2027-03-31")})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"expires":"2027-03-31"}` {
		t.Fatalf("marshalled as %s", raw)
	}
	var back holder
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.Expires != MustParseDate("2027-03-31") {
		t.Fatalf("came back as %v", back.Expires)
	}

	// The zero date goes out as "" so a date input will accept it.
	raw, _ = json.Marshal(holder{})
	if string(raw) != `{"expires":""}` {
		t.Fatalf("the unrecorded date marshalled as %s", raw)
	}
	var empty holder
	if err := json.Unmarshal([]byte(`{"expires":""}`), &empty); err != nil || !empty.Expires.Zero() {
		t.Fatalf("got %v / %v", empty.Expires, err)
	}

	// An older data file wrote the three numbers out as an object.
	var old holder
	if err := json.Unmarshal([]byte(`{"expires":{"year":2027,"month":3,"day":31}}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.Expires != MustParseDate("2027-03-31") {
		t.Fatalf("the old shape came back as %v", old.Expires)
	}

	// A date that is not a date must not load silently as the zero date,
	// because the zero date means "no expiry recorded" and that is a claim.
	if err := json.Unmarshal([]byte(`{"expires":"2027-02-30"}`), &old); err == nil {
		t.Fatal("2027-02-30 loaded from a data file without complaint")
	}
}
