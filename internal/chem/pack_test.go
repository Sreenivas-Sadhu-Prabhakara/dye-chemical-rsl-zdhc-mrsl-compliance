package chem

import (
	"encoding/csv"
	"strings"
	"testing"
)

func readyRegister(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Factory = Factory{Name: "A Dye House", Locality: "Tiruppur", Market: "IN"}
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "7664-93-9")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")
	openOrder(t, r, "PO-1", []ListRef{fixtureRef(fixtureVersion)}, "2026-07-01", "2026-08-31")
	putOnOrder(t, r, "PO-1", "red-rb")
	return r
}

func TestAPackRefusesToCallItselfCompleteWhileAnythingIsUnassessed(t *testing.T) {
	r := readyRegister(t)
	addChemical(t, r, "never", "Never Tested Dye", "")
	putOnOrder(t, r, "PO-1", "never")

	pack, err := r.Pack("PO-1", asOf)
	if err != nil {
		t.Fatal(err)
	}
	if pack.Complete {
		t.Fatal("a pack with an unassessed chemical on it called itself complete")
	}
	if pack.Stamp != StampIncomplete {
		t.Fatalf("the stamp is %q", pack.Stamp)
	}
	if !strings.Contains(pack.Refusal, "not been checked against a restricted substance list at all") {
		t.Fatalf("the refusal reads %q", pack.Refusal)
	}

	var sheet strings.Builder
	if err := WritePackText(&sheet, pack); err != nil {
		t.Fatal(err)
	}
	text := sheet.String()
	if !strings.Contains(text, string(StampIncomplete)) {
		t.Fatal("the stamp is not on the printed sheet")
	}
	if !strings.Contains(text, "UNASSESSED — never checked against a list") {
		t.Fatal("the count section does not give unassessed its own line")
	}
}

func TestACompletePackStillNeverSaysCompliant(t *testing.T) {
	pack, err := readyRegister(t).Pack("PO-1", asOf)
	if err != nil {
		t.Fatal(err)
	}
	if !pack.Complete || pack.Stamp != StampComplete {
		t.Fatalf("stamp %q, complete %v, refusal %q", pack.Stamp, pack.Complete, pack.Refusal)
	}

	var sheet strings.Builder
	if err := WritePackText(&sheet, pack); err != nil {
		t.Fatal(err)
	}
	text := sheet.String()
	if strings.Contains(strings.ToLower(text), "is compliant") || strings.Contains(strings.ToLower(text), "certified") {
		t.Fatal("the pack claims compliance")
	}
	if !strings.Contains(text, "makes nobody compliant") {
		t.Fatal("the pack does not disclaim compliance")
	}
	// The layout disclosure, word for word, on the sheet itself.
	if !strings.Contains(text, "This layout is this tool's own working layout") {
		t.Fatal("the layout is not disclosed on the pack")
	}
	// It has to say which chemicals were checked against which list version.
	if !strings.Contains(text, "THE LISTS THESE CHEMICALS WERE CHECKED AGAINST") {
		t.Fatal("the pack does not name the lists section")
	}
	for _, want := range []string{"Example buyer list (a fixture)", fixtureVersion, "R-1", "Everzol Red RB", "7664-93-9", "PO-1"} {
		if !strings.Contains(text, want) {
			t.Errorf("the pack does not name %q", want)
		}
	}
	if !strings.Contains(text, "confirmed     yes") {
		t.Error("the pack does not say whether the list was confirmed")
	}
}

func TestAPackOnAnUnconfirmedListGoesOutAsADraft(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, false)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")

	pack, err := r.Pack("", asOf)
	if err != nil {
		t.Fatal(err)
	}
	if pack.Stamp != StampUnverified || pack.Complete {
		t.Fatalf("stamp %q, complete %v", pack.Stamp, pack.Complete)
	}
	if !strings.Contains(pack.Refusal, "never confirmed against the published document") {
		t.Fatalf("the refusal reads %q", pack.Refusal)
	}
}

func TestAPackOnATamperedRegisterRefusesToGoOut(t *testing.T) {
	r := readyRegister(t)
	r.Entries[2].Payload.Supplier = "somebody else entirely"

	pack, err := r.Pack("PO-1", asOf)
	if err != nil {
		t.Fatal(err)
	}
	if pack.Complete {
		t.Fatal("a pack from a register whose chain does not verify called itself complete")
	}
	if !strings.Contains(pack.Refusal, "hash chain does not verify") {
		t.Fatalf("the refusal reads %q", pack.Refusal)
	}
	var sheet strings.Builder
	if err := WritePackText(&sheet, pack); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sheet.String(), "DOES NOT VERIFY") {
		t.Fatal("the sheet does not say the chain is broken")
	}
}

func TestAPackWithNoListLoadedSaysNothingWasChecked(t *testing.T) {
	r := New()
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	pack, err := r.Pack("", asOf)
	if err != nil {
		t.Fatal(err)
	}
	var sheet strings.Builder
	if err := WritePackText(&sheet, pack); err != nil {
		t.Fatal(err)
	}
	text := sheet.String()
	if !strings.Contains(text, "No restricted substance list has been loaded into this tool.") {
		t.Fatalf("the lists section reads:\n%s", text)
	}
	if !strings.Contains(text, "Nothing below has been checked against anything.") {
		t.Fatal("the pack does not say that nothing was checked")
	}
}

func TestThePackCSVHasOneRowPerChemicalPerListAndKeepsTheColumnsStable(t *testing.T) {
	r := readyRegister(t)
	addChemical(t, r, "never", "Never Tested Dye", "")
	putOnOrder(t, r, "PO-1", "never")
	pack, err := r.Pack("PO-1", asOf)
	if err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if err := WritePackCSV(&out, pack); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(out.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("%d rows, want a header and two chemicals", len(rows))
	}
	if len(rows[0]) != len(packCSVHeader) {
		t.Fatalf("the header has %d columns, the layout says %d", len(rows[0]), len(packCSVHeader))
	}
	for _, row := range rows[1:] {
		if len(row) != len(packCSVHeader) {
			t.Fatalf("a data row has %d columns, the header has %d", len(row), len(packCSVHeader))
		}
	}
	// Every row carries the stamp, so a spreadsheet pulled apart still says
	// the pack it came from was a draft.
	stamp := index(rows[0], "pack_stamp")
	status := index(rows[0], "status")
	for _, row := range rows[1:] {
		if row[stamp] != string(StampIncomplete) {
			t.Fatalf("a row carries stamp %q", row[stamp])
		}
	}
	// And the unassessed chemical is unassessed in the CSV too.
	seen := map[string]bool{}
	for _, row := range rows[1:] {
		seen[row[status]] = true
	}
	if !seen[string(StatusUnassessed)] || !seen[string(StatusCleared)] {
		t.Fatalf("the statuses in the CSV are %v", seen)
	}
	// Days left is only populated where it means something.
	left := index(rows[0], "days_left")
	elapsed := index(rows[0], "days_elapsed")
	for _, row := range rows[1:] {
		if row[status] == string(StatusUnassessed) && (row[left] != "" || row[elapsed] != "") {
			t.Fatalf("an unassessed row carries a countdown: %q / %q", row[left], row[elapsed])
		}
	}
}

func TestTheInventoryCSVMarksDeclarationsAsClaims(t *testing.T) {
	r := readyRegister(t)
	mustAppend(t, r, entryOf(KindDeclaration, "2026-03-03", Payload{
		ChemicalID: "red-rb", Claim: "free of restricted azo amines", ClaimedBy: "Supplier Co"}))

	var out strings.Builder
	if err := WriteInventoryCSV(&out, r.Chemicals()); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "a claim, not a test") {
		t.Fatalf("the inventory export does not mark a declaration as a claim:\n%s", text)
	}
	if !strings.Contains(text, "R-1") || !strings.Contains(text, "expires 2027-03-01") {
		t.Fatalf("the inventory export does not carry the report:\n%s", text)
	}
}

func TestAReportWithNoExpiryExportsAsNoExpiryRecorded(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2026-03-01", "")

	var out strings.Builder
	if err := WriteInventoryCSV(&out, r.Chemicals()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "no expiry recorded") {
		t.Fatalf("a report with no expiry exported as something else:\n%s", out.String())
	}

	// And on the board it is not valid.
	row := r.Board(asOf).Rows[0]
	if row.Status != StatusExpired || row.Findings[0].Outcome != OutcomeNoExpiry {
		t.Fatalf("a report with no expiry reads %q / %q", row.Status, row.Findings[0].Outcome)
	}
	if !strings.Contains(row.Findings[0].Detail, "not the same as valid") {
		t.Fatalf("the finding reads %q", row.Findings[0].Detail)
	}
}

func TestTheRegisterExportKeepsSupersededRows(t *testing.T) {
	r := readyRegister(t)
	mustAppend(t, r, Entry{Kind: KindChemicalAdded, EventOn: MustParseDate("2026-03-05"), By: "A. Storekeeper",
		Supersedes: 3, Reason: "the supplier was recorded from the wrong invoice",
		Payload: Payload{ChemicalID: "red-rb", TradeName: "Everzol Red RB", CAS: "7664-93-9", Supplier: "The Right Supplier"}})

	var out strings.Builder
	if err := WriteRegisterCSV(&out, r); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(out.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(r.Entries)+1 {
		t.Fatalf("%d rows for %d entries", len(rows), len(r.Entries))
	}
	supersededBy := index(rows[0], "superseded_by")
	reason := index(rows[0], "reason")
	if rows[3][supersededBy] == "" {
		t.Fatal("the superseded row is not marked as superseded")
	}
	last := rows[len(rows)-1]
	if !strings.Contains(last[reason], "wrong invoice") {
		t.Fatalf("the correction's reason is not exported: %q", last[reason])
	}
}

func index(header []string, name string) int {
	for i, cell := range header {
		if cell == name {
			return i
		}
	}
	panic("no column " + name)
}
