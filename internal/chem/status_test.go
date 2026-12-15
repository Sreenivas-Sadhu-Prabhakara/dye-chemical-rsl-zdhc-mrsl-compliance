package chem

import (
	"strings"
	"testing"
)

var asOf = MustParseDate("2026-06-01")

func fixtureRef(version string) ListRef {
	return ListRef{Key: fixtureListKey, Version: version}
}

// ---------- the line that matters most ----------

func TestWithNoListLoadedNothingIsSafeAndTheHeadlineSaysSo(t *testing.T) {
	r := New()
	mustAppend(t, r, entryOf(KindChemicalAdded, "2026-03-01", Payload{
		ChemicalID: "red-rb", TradeName: "Everzol Red RB", CAS: "7732-18-5", Supplier: "Supplier Co"}))

	board := r.Board(asOf)
	if board.Counts.Cleared != 0 {
		t.Fatalf("%d chemicals were cleared with no list loaded", board.Counts.Cleared)
	}
	if board.Counts.Unassessed != 1 {
		t.Fatalf("the unassessed count is %d, want 1", board.Counts.Unassessed)
	}
	if !strings.Contains(board.Headline, "No restricted substance list has been loaded") {
		t.Fatalf("the headline reads %q", board.Headline)
	}
	// The dangerous phrasing, in every shape it could take.
	for _, forbidden := range []string{"no banned", "none found", "all clear", "no restricted substances found", "compliant"} {
		if strings.Contains(strings.ToLower(board.Headline), forbidden) {
			t.Fatalf("the headline says %q, which reads as a pass: %q", forbidden, board.Headline)
		}
	}
	if board.Complete {
		t.Fatal("a board with no list loaded called itself complete")
	}
	if len(board.Blockers) == 0 {
		t.Fatal("a board with no list loaded listed no blockers")
	}
}

func TestAnEmptyListMatchesNothingAndSaysThatIsNotTheSameThing(t *testing.T) {
	r := New()
	mustAppend(t, r, entryOf(KindListLoaded, "2026-02-01", Payload{
		ListKey: fixtureListKey, ListName: "Example buyer list (a fixture)", ListVersion: fixtureVersion,
		ListSource: "a file with nothing in it", Substances: []Substance{}}))
	mustAppend(t, r, entryOf(KindListConfirmed, "2026-02-02", Payload{
		ListKey: fixtureListKey, ListVersion: fixtureVersion, ListSource: "x"}))
	addChemical(t, r, "red-rb", "Everzol Red RB", "7732-18-5")

	board := r.Board(asOf)
	if board.Counts.Cleared != 0 {
		t.Fatal("an empty list cleared something")
	}
	found := false
	for _, blocker := range board.Blockers {
		if strings.Contains(blocker, "An empty list matches nothing") {
			found = true
		}
	}
	if !found {
		t.Fatalf("an empty loaded list was not called out: %v", board.Blockers)
	}
}

func TestAChemicalAbsentFromALoadedListIsUnassessedNotCompliant(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	// CAS of methanol: not on the fixture list, and no report filed.
	addChemical(t, r, "levelling-agent", "Albegal B", "67-56-1")

	board := r.Board(asOf)
	row := board.Rows[0]
	if row.Status != StatusUnassessed {
		t.Fatalf("a chemical absent from the list is %q, want unassessed", row.Status)
	}
	if board.Counts.Cleared != 0 {
		t.Fatal("absence from the list produced a clearance")
	}
	detail := row.Findings[0].Detail
	if !strings.Contains(detail, "says only that the list does not name it") {
		t.Fatalf("the finding does not explain what absence means: %q", detail)
	}
	if !strings.Contains(detail, "Unassessed, not clear") {
		t.Fatalf("the finding does not refuse to call it clear: %q", detail)
	}
}

func TestAChemicalNamedOnTheLoadedListIsRestrictedAndNoReportClearsIt(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "fixture-a", "Drum of fixture substance A", "7732-18-5")
	fileReport(t, r, "fixture-a", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")

	board := r.Board(asOf)
	row := board.Rows[0]
	if row.Status != StatusRestricted {
		t.Fatalf("a substance named on the list is %q, want restricted", row.Status)
	}
	if row.Findings[0].Outcome != OutcomeNamedOnList {
		t.Fatalf("the outcome is %q", row.Findings[0].Outcome)
	}
	if !strings.Contains(row.Findings[0].Detail, "a test report does not clear it") {
		t.Fatalf("a passing report appeared to clear a listed substance: %q", row.Findings[0].Detail)
	}
	if board.Counts.Cleared != 0 {
		t.Fatal("a listed substance was counted as cleared")
	}
}

func TestAChemicalWithNoReportIsUnassessedEvenWhenEverythingElseIsInPlace(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")

	board := r.Board(asOf)
	row := board.Rows[0]
	if row.Status != StatusUnassessed {
		t.Fatalf("a chemical with no report is %q, want unassessed", row.Status)
	}
	if row.Findings[0].Outcome != OutcomeNoReport {
		t.Fatalf("the outcome is %q", row.Findings[0].Outcome)
	}
	// And the missing CAS number is its own stated problem, not a silence.
	if len(row.Notes) == 0 || !strings.Contains(row.Notes[0], "cannot be matched against any list by identity") {
		t.Fatalf("a chemical with no CAS number said nothing about it: %v", row.Notes)
	}
}

func TestAFailedReportIsRestrictedRatherThanMerelyExpired(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "fail", "2026-03-01", "2027-03-01")

	row := r.Board(asOf).Rows[0]
	if row.Status != StatusRestricted {
		t.Fatalf("a failed report leaves the chemical %q, want restricted", row.Status)
	}
	if !strings.Contains(row.Findings[0].Detail, "FAILED") {
		t.Fatalf("the finding does not say the report failed: %q", row.Findings[0].Detail)
	}
}

func TestAPassAgainstAnotherVersionIsNotAPass(t *testing.T) {
	r := New()
	loadFixtureList(t, r, "fixture-v1", true)
	loadFixtureList(t, r, "fixture-v2", true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", "fixture-v1", "pass", "2026-03-01", "2027-03-01")

	// The register board checks against the newest loaded version, v2.
	row := r.Board(asOf).Rows[0]
	if row.Status != StatusExpired {
		t.Fatalf("a pass against v1 measured against v2 is %q", row.Status)
	}
	if row.Findings[0].Outcome != OutcomeVersionMismatch {
		t.Fatalf("the outcome is %q", row.Findings[0].Outcome)
	}
	if !strings.Contains(row.Findings[0].Detail, "is not a pass against this one") {
		t.Fatalf("the finding does not explain the version problem: %q", row.Findings[0].Detail)
	}
}

func TestAnUnconfirmedListMakesEveryVerdictUnverified(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, false) // loaded but never confirmed
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")

	board := r.Board(asOf)
	row := board.Rows[0]
	if row.Status != StatusCleared {
		t.Fatalf("status is %q, want cleared", row.Status)
	}
	if row.Findings[0].ListConfirmed {
		t.Fatal("the list reports itself as confirmed")
	}
	if !strings.Contains(row.Findings[0].Detail, "unverified") {
		t.Fatalf("a verdict against an unconfirmed list does not say so: %q", row.Findings[0].Detail)
	}
	if board.Complete {
		t.Fatal("a board resting on an unconfirmed list called itself complete")
	}
	if !strings.Contains(board.Headline, "unverified") {
		t.Fatalf("the headline hides the unconfirmed list: %q", board.Headline)
	}
}

func TestEveryVerdictNamesSubstanceListVersionReportAndExpiry(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "7664-93-9")
	fileReport(t, r, "red-rb", "R-77", fixtureVersion, "pass", "2026-03-01", "2027-03-01")

	row := r.Board(asOf).Rows[0]
	for _, want := range []string{"Example buyer list (a fixture)", fixtureVersion, "R-77", "A Test House", "2027-03-01"} {
		if !strings.Contains(row.Findings[0].Detail, want) {
			t.Errorf("the verdict does not name %q: %q", want, row.Findings[0].Detail)
		}
	}
	if !strings.Contains(row.Headline, "Everzol Red RB") || !strings.Contains(row.Headline, "7664-93-9") {
		t.Errorf("the headline does not name the substance: %q", row.Headline)
	}
}

func TestARequiredListThatWasNeverLoadedIsTheLoudestRow(t *testing.T) {
	r := New()
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	reqs := r.RequirementsFor([]ListRef{{Key: "zdhc-mrsl", Version: "whatever-the-buyer-named"}}, "named by the buyer")
	board := AssessAll(r.Chemicals(), reqs, asOf, Window{})

	if board.Counts.Unassessed != 1 || board.Counts.Cleared != 0 {
		t.Fatalf("counts are %+v", board.Counts)
	}
	if board.Rows[0].Findings[0].Outcome != OutcomeListNotLoaded {
		t.Fatalf("the outcome is %q", board.Rows[0].Findings[0].Outcome)
	}
	if !strings.Contains(board.Rows[0].Findings[0].Detail, "has not been loaded into this tool") {
		t.Fatalf("the finding reads %q", board.Rows[0].Findings[0].Detail)
	}
}

func TestUnassessedIsNeverFoldedIntoACleanCount(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "cleared", "Cleared Dye", "")
	fileReport(t, r, "cleared", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")
	addChemical(t, r, "lapsed", "Lapsed Dye", "")
	fileReport(t, r, "lapsed", "R-2", fixtureVersion, "pass", "2025-03-01", "2026-03-01")
	addChemical(t, r, "never", "Never Tested Dye", "")
	addChemical(t, r, "listed", "Fixture A Drum", "7732-18-5")

	board := r.Board(asOf)
	want := Counts{Total: 4, Restricted: 1, Unassessed: 1, Expired: 1, Cleared: 1}
	if board.Counts != want {
		t.Fatalf("counts are %+v, want %+v", board.Counts, want)
	}
	// Worst first, and unassessed above expired so it cannot be skimmed past.
	order := []Status{StatusRestricted, StatusUnassessed, StatusExpired, StatusCleared}
	for i, row := range board.Rows {
		if row.Status != order[i] {
			t.Fatalf("row %d is %q, want %q", i, row.Status, order[i])
		}
	}
}

func TestASupplierDeclarationIsRecordedAsAClaimAndNeverAsClearance(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	mustAppend(t, r, entryOf(KindDeclaration, "2026-03-03", Payload{
		ChemicalID: "red-rb", Claim: "free of restricted azo amines", ClaimedBy: "Supplier Co"}))
	mustAppend(t, r, entryOf(KindProgrammeStatus, "2026-03-04", Payload{
		ChemicalID: "red-rb", Programme: "ZDHC Gateway", Level: "Level 3 as printed on the certificate",
		Reference: "GW-0000"}))

	row := r.Board(asOf).Rows[0]
	if row.Status != StatusUnassessed {
		t.Fatalf("a declaration and a programme level cleared the chemical: %q", row.Status)
	}
	joined := strings.Join(row.Notes, " ")
	if !strings.Contains(joined, "a claim, not a test result") {
		t.Fatalf("the declaration is not marked as a claim: %q", joined)
	}
	if !strings.Contains(joined, "verifies nothing") {
		t.Fatalf("the programme level is not marked as transcribed: %q", joined)
	}
}

func TestAPossibleNameMatchIsFlaggedRatherThanIgnored(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	// Same name as a line on the list, a different CAS number.
	mustAppend(t, r, entryOf(KindChemicalAdded, "2026-03-01", Payload{
		ChemicalID: "sub-a", TradeName: "Trade name", ChemicalName: "fixture substance a",
		CAS: "67-56-1", Supplier: "Supplier Co"}))

	row := r.Board(asOf).Rows[0]
	if row.Status != StatusRestricted {
		t.Fatalf("a name match was not flagged: %q", row.Status)
	}
	if row.Findings[0].Outcome != OutcomePossibleMatch {
		t.Fatalf("the outcome is %q", row.Findings[0].Outcome)
	}
	if !strings.Contains(row.Findings[0].Detail, "costs a shipment") {
		t.Fatalf("the finding does not explain why it errs this way: %q", row.Findings[0].Detail)
	}
}

// ---------- the expiry engine ----------

func TestExpiryNeverRecordedIsNotValid(t *testing.T) {
	v := AssessExpiry(Date{}, asOf, Window{})
	if v.State != ExpiryNotRecorded {
		t.Fatalf("state is %q", v.State)
	}
	if !strings.Contains(v.Note, "no expiry recorded") {
		t.Fatalf("the note reads %q", v.Note)
	}
	if !strings.Contains(v.Note, "not the same as valid") {
		t.Fatalf("the note does not refuse to call it valid: %q", v.Note)
	}
	if strings.Contains(v.Note, "days left") {
		t.Fatalf("a missing expiry produced a countdown: %q", v.Note)
	}
	if v.DaysLeft != 0 || v.DaysElapsed != 0 {
		t.Fatalf("a missing expiry produced numbers: %+v", v)
	}
}

func TestAnExpiredReportReadsAsExpiredWithTheDaysThatHaveGoneBy(t *testing.T) {
	v := AssessExpiry(MustParseDate("2026-05-02"), asOf, Window{})
	if v.State != ExpiryExpired {
		t.Fatalf("state is %q", v.State)
	}
	if v.DaysElapsed != 30 {
		t.Fatalf("days elapsed is %d, want 30", v.DaysElapsed)
	}
	if !strings.Contains(v.Note, "expired on 2026-05-02, 30 days ago") {
		t.Fatalf("the note reads %q", v.Note)
	}
	// The bug this exists to stop.
	if strings.Contains(v.Note, "0 days left") || strings.Contains(v.Note, "days left") {
		t.Fatalf("an expired report reads as a countdown: %q", v.Note)
	}
	if v.DaysLeft != 0 {
		t.Fatalf("an expired report reports %d days left", v.DaysLeft)
	}
}

func TestOneDayExpiredReadsInTheSingular(t *testing.T) {
	v := AssessExpiry(MustParseDate("2026-05-31"), asOf, Window{})
	if v.State != ExpiryExpired || !strings.Contains(v.Note, "1 day ago") {
		t.Fatalf("got %q", v.Note)
	}
}

func TestTheExpiryDayItselfIsStillValid(t *testing.T) {
	v := AssessExpiry(asOf, asOf, Window{})
	if v.State != ExpiryCurrent {
		t.Fatalf("a report expiring today is %q", v.State)
	}
	if v.DaysLeft != 0 {
		t.Fatalf("days left is %d, want 0", v.DaysLeft)
	}
	if !strings.Contains(v.Note, "valid through the whole of today") {
		t.Fatalf("the note reads %q", v.Note)
	}
	// And the day after, it is not.
	next := AssessExpiry(asOf, AddDays(asOf, 1), Window{})
	if next.State != ExpiryExpired || next.DaysElapsed != 1 {
		t.Fatalf("the day after expiry reads %+v", next)
	}
}

func TestAReportThatLapsesInsideTheProductionWindowDoesNotCoverTheOrder(t *testing.T) {
	window := Window{From: MustParseDate("2026-06-15"), To: MustParseDate("2026-08-31")}
	v := AssessExpiry(MustParseDate("2026-07-15"), asOf, window)
	if v.State != ExpiryInWindow {
		t.Fatalf("state is %q, want it flagged against the window", v.State)
	}
	if !strings.Contains(v.Note, "inside the production window ending 2026-08-31") {
		t.Fatalf("the note reads %q", v.Note)
	}
	// Valid today, and that is exactly the trap: it is still 44 days away.
	if v.DaysLeft != 44 {
		t.Fatalf("days left is %d, want 44", v.DaysLeft)
	}

	// Before the window even opens is worse and reads differently.
	early := AssessExpiry(MustParseDate("2026-06-10"), asOf, window)
	if early.State != ExpiryInWindow || !strings.Contains(early.Note, "before production on this order even starts") {
		t.Fatalf("got %q", early.Note)
	}

	// A report that runs to the last day of the window covers it.
	exact := AssessExpiry(MustParseDate("2026-08-31"), asOf, window)
	if exact.State != ExpiryCurrent {
		t.Fatalf("a report valid to the last day of the window is %q", exact.State)
	}
}

func TestAWindowIsIgnoredWhenNoneWasGiven(t *testing.T) {
	v := AssessExpiry(MustParseDate("2026-07-15"), asOf, Window{})
	if v.State != ExpiryCurrent || !strings.Contains(v.Note, "44 days left") {
		t.Fatalf("got %+v", v)
	}
}

func TestExpiryStatesCoverEveryOrderingOfTheThreeDates(t *testing.T) {
	window := Window{From: MustParseDate("2026-07-01"), To: MustParseDate("2026-07-31")}
	cases := []struct {
		expires string
		want    ExpiryState
		why     string
	}{
		{"2026-01-01", ExpiryExpired, "long gone"},
		{"2026-05-31", ExpiryExpired, "yesterday"},
		{"2026-06-01", ExpiryInWindow, "valid today, and useless to an order dyed in July"},
		{"2026-06-30", ExpiryInWindow, "lapses before production starts"},
		{"2026-07-01", ExpiryInWindow, "lapses on the first day of production"},
		{"2026-07-30", ExpiryInWindow, "lapses one day before production ends"},
		{"2026-07-31", ExpiryCurrent, "covers the last day of production"},
		{"2027-01-01", ExpiryCurrent, "well clear"},
	}
	for _, c := range cases {
		got := AssessExpiry(MustParseDate(c.expires), asOf, window)
		if got.State != c.want {
			t.Errorf("%s (%s): state %q, want %q", c.expires, c.why, got.State, c.want)
		}
	}
}

func TestStatusLabelsNeverSayCompliant(t *testing.T) {
	for _, s := range []Status{StatusRestricted, StatusUnassessed, StatusExpired, StatusCleared} {
		label := strings.ToLower(s.Label())
		if strings.Contains(label, "compliant") || strings.Contains(label, "certified") {
			t.Errorf("%q reads %q", s, s.Label())
		}
	}
	if !strings.Contains(StatusCleared.Label(), "named list version") {
		t.Errorf("cleared does not say what it was cleared against: %q", StatusCleared.Label())
	}
	if !strings.Contains(StatusUnassessed.Label(), "not checked") {
		t.Errorf("unassessed does not say it was not checked: %q", StatusUnassessed.Label())
	}
}
