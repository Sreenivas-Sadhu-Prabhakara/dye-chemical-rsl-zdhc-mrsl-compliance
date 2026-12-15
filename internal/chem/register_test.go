package chem

import (
	"strings"
	"testing"
)

// Everything in these fixtures is made up, and deliberately so. The "lists"
// below are named as fixtures and their substances are called A, B and C, with
// the CAS numbers of water and table salt standing in for them. No test in this
// repository contains a line of any real restricted substance list, because the
// tool ships none: a factory loads its own copy and this tool only ever holds
// what it was given.

const (
	fixtureListKey = "buyer-list"
	fixtureVersion = "fixture-v1"
)

func entryOf(kind Kind, on string, p Payload) Entry {
	return Entry{Kind: kind, EventOn: MustParseDate(on), By: "A. Storekeeper", Payload: p}
}

func mustAppend(t *testing.T, r *Register, e Entry) Entry {
	t.Helper()
	saved, err := r.Append(e)
	if err != nil {
		t.Fatalf("appending a %s: %v", e.Kind, err)
	}
	return saved
}

// loadFixtureList puts one made-up list in, with two substances on it.
func loadFixtureList(t *testing.T, r *Register, version string, confirm bool) {
	t.Helper()
	mustAppend(t, r, entryOf(KindListLoaded, "2026-02-01", Payload{
		ListKey: fixtureListKey, ListName: "Example buyer list (a fixture)", ListVersion: version,
		ListIssuer: "a fictional buyer", ListSource: "the fixture in this repository",
		ListDated: MustParseDate("2026-01-15"),
		Substances: []Substance{
			{Name: "Fixture substance A", CAS: "7732-18-5", Limit: "not detected"},
			{Name: "Fixture substance B", CAS: "7647-14-5", Limit: "20 mg/kg as printed"},
		},
	}))
	if confirm {
		mustAppend(t, r, entryOf(KindListConfirmed, "2026-02-02", Payload{
			ListKey: fixtureListKey, ListVersion: version,
			ListSource: "checked line by line against the PDF the buyer sent on 2026-01-20",
		}))
	}
}

func addChemical(t *testing.T, r *Register, id, trade, cas string) {
	t.Helper()
	mustAppend(t, r, entryOf(KindChemicalAdded, "2026-03-01", Payload{
		ChemicalID: id, TradeName: trade, CAS: cas, Supplier: "Supplier Co",
		Form: "reactive dye", Location: "rack 3",
	}))
}

func fileReport(t *testing.T, r *Register, chemicalID, number, version, outcome, issued, expires string) {
	t.Helper()
	mustAppend(t, r, entryOf(KindReportFiled, "2026-03-02", Payload{
		ChemicalID: chemicalID, ReportNumber: number, Lab: "A Test House",
		TestedTo: []ListRef{{Key: fixtureListKey, Version: version}},
		IssuedOn: MustParseDate(issued), ExpiresOn: parseOrZero(expires),
		Outcome: outcome, Kept: "cabinet 2",
	}))
}

func parseOrZero(raw string) Date {
	if raw == "" {
		return Date{}
	}
	return MustParseDate(raw)
}

func TestRegisterStartsEmptyAndProjectsNothing(t *testing.T) {
	r := New()
	if len(r.Chemicals()) != 0 || len(r.Lists()) != 0 || len(r.Orders()) != 0 {
		t.Fatal("a new register is not empty")
	}
	if breaks := r.Verify(); len(breaks) != 0 {
		t.Fatalf("an empty chain does not verify: %v", breaks)
	}
}

func TestAppendStampsAndChains(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, false)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")

	if len(r.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(r.Entries))
	}
	first, second := r.Entries[0], r.Entries[1]
	if first.Seq != 1 || second.Seq != 2 {
		t.Fatalf("sequence numbers are %d and %d", first.Seq, second.Seq)
	}
	if first.PrevHash != "" {
		t.Fatal("the first entry points at something before it")
	}
	if second.PrevHash != first.Hash {
		t.Fatal("the second entry does not follow on from the first")
	}
	if first.HashForm != HashFormV1 {
		t.Fatalf("the hash form was not tagged: %q", first.HashForm)
	}
	if first.RecordedAt.IsZero() {
		t.Fatal("the recording time was not stamped")
	}
	// The recording time and the asserted event date are two different fields
	// and neither is derived from the other.
	if first.EventOn != MustParseDate("2026-02-01") {
		t.Fatalf("the event date was changed to %v", first.EventOn)
	}
}

func TestEveryEntryNeedsAnEventDateAndARecorder(t *testing.T) {
	r := New()
	if _, err := r.Append(Entry{Kind: KindListLoaded, By: "x", Payload: Payload{ListKey: "k", ListName: "n", ListVersion: "v"}}); err == nil {
		t.Fatal("an entry with no event date was accepted")
	}
	if _, err := r.Append(Entry{Kind: KindListLoaded, EventOn: MustParseDate("2026-01-01"),
		Payload: Payload{ListKey: "k", ListName: "n", ListVersion: "v"}}); err == nil {
		t.Fatal("an entry with nobody's name on it was accepted")
	}
}

func TestAnEventDateInTheFutureIsRefused(t *testing.T) {
	r := New()
	future := AddDays(Today(), 30)
	_, err := r.Append(Entry{Kind: KindListLoaded, EventOn: future, By: "x",
		Payload: Payload{ListKey: "k", ListName: "n", ListVersion: "v"}})
	if err == nil {
		t.Fatal("an entry dated a month from now was accepted")
	}
}

func TestALoadedListMustCarryItsVersion(t *testing.T) {
	r := New()
	_, err := r.Append(entryOf(KindListLoaded, "2026-02-01", Payload{
		ListKey: "mrsl", ListName: "A list", ListVersion: "  ",
	}))
	if err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("a list with no version was accepted: %v", err)
	}
}

func TestABadCASAnywhereIsRefusedRatherThanStored(t *testing.T) {
	r := New()
	_, err := r.Append(entryOf(KindListLoaded, "2026-02-01", Payload{
		ListKey: "k", ListName: "n", ListVersion: "v",
		Substances: []Substance{{Name: "A", CAS: "7732-18-4"}},
	}))
	if err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Fatalf("a list line with a broken CAS number was accepted: %v", err)
	}

	r = New()
	_, err = r.Append(entryOf(KindChemicalAdded, "2026-03-01", Payload{
		ChemicalID: "x", TradeName: "X", CAS: "7732-18-4",
	}))
	if err == nil {
		t.Fatal("a chemical with a broken CAS number was accepted")
	}
	if len(r.Entries) != 0 {
		t.Fatal("a refused entry still went into the register")
	}
}

func TestThereIsNoEditPathOnlyASupersedingEntry(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "7732-18-5")

	// The same code again is refused outright: this is what stops an edit.
	if _, err := r.Append(entryOf(KindChemicalAdded, "2026-03-05", Payload{
		ChemicalID: "red-rb", TradeName: "Everzol Red RB", CAS: "",
	})); err == nil {
		t.Fatal("the same chemical code was accepted twice")
	}

	// A correction has to say why.
	if _, err := r.Append(Entry{Kind: KindChemicalAdded, EventOn: MustParseDate("2026-03-05"),
		By: "A. Storekeeper", Supersedes: 3,
		Payload: Payload{ChemicalID: "red-rb", TradeName: "Everzol Red RB"}}); err == nil {
		t.Fatal("a correction with no reason was accepted")
	}

	corrected := mustAppend(t, r, Entry{Kind: KindChemicalAdded, EventOn: MustParseDate("2026-03-05"),
		By: "A. Storekeeper", Supersedes: 3, Reason: "the CAS number was transcribed from the wrong line of the invoice",
		Payload: Payload{ChemicalID: "red-rb", TradeName: "Everzol Red RB", CAS: "7647-14-5", Supplier: "Supplier Co"}})

	// The original is still in the register — nothing is ever removed.
	if len(r.Entries) != 4 {
		t.Fatalf("the register has %d entries, want 4", len(r.Entries))
	}
	if r.Entries[2].Payload.CAS != "7732-18-5" {
		t.Fatal("the original entry was changed instead of superseded")
	}
	if got := r.Superseded()[3]; got != corrected.Seq {
		t.Fatalf("entry 3 is marked superseded by %d, want %d", got, corrected.Seq)
	}

	// The projection follows the correction.
	chemical, ok := r.Chemical("red-rb")
	if !ok || chemical.CAS != "7647-14-5" {
		t.Fatalf("the current picture is %v", chemical)
	}
	if chemical.CorrectedOf != 3 {
		t.Fatalf("the corrected row does not point back at entry 3: %d", chemical.CorrectedOf)
	}

	// And an entry can only be superseded once.
	if _, err := r.Append(Entry{Kind: KindChemicalAdded, EventOn: MustParseDate("2026-03-06"),
		By: "x", Supersedes: 3, Reason: "again",
		Payload: Payload{ChemicalID: "red-rb", TradeName: "X"}}); err == nil {
		t.Fatal("entry 3 was superseded twice")
	}
}

func TestASupersedingEntryMustBeOfTheSameKind(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, false)
	_, err := r.Append(Entry{Kind: KindChemicalAdded, EventOn: MustParseDate("2026-03-01"),
		By: "x", Supersedes: 1, Reason: "nonsense",
		Payload: Payload{ChemicalID: "a", TradeName: "A"}})
	if err == nil {
		t.Fatal("a chemical entry superseded a list-loaded entry")
	}
}

func TestRetractionWithdrawsWithoutRemoving(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")

	if _, err := r.Append(entryOf(KindRetraction, "2026-03-04", Payload{})); err == nil {
		t.Fatal("a retraction with nothing named was accepted")
	}

	mustAppend(t, r, Entry{Kind: KindRetraction, EventOn: MustParseDate("2026-03-04"), By: "A. Storekeeper",
		Supersedes: 3, Reason: "the drum was recorded against the wrong factory"})

	if _, ok := r.Chemical("red-rb"); ok {
		t.Fatal("a withdrawn chemical is still in the current picture")
	}
	if len(r.Entries) != 4 {
		t.Fatal("the withdrawn row was removed from the register")
	}
	if breaks := r.Verify(); len(breaks) != 0 {
		t.Fatalf("the chain broke: %v", breaks)
	}
}

func TestAReportHasToNameALoadedListAndAnOutcome(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")

	base := Payload{ChemicalID: "red-rb", ReportNumber: "R-1", Lab: "A Test House",
		IssuedOn: MustParseDate("2026-03-01"), ExpiresOn: MustParseDate("2027-03-01"), Outcome: "pass"}

	noList := base
	if _, err := r.Append(entryOf(KindReportFiled, "2026-03-02", noList)); err == nil {
		t.Fatal("a report that names no list was accepted")
	}

	unknownList := base
	unknownList.TestedTo = []ListRef{{Key: "some-other-list", Version: "v1"}}
	if _, err := r.Append(entryOf(KindReportFiled, "2026-03-02", unknownList)); err == nil {
		t.Fatal("a report against a list that was never loaded was accepted")
	}

	noVersion := base
	noVersion.TestedTo = []ListRef{{Key: fixtureListKey, Version: ""}}
	if _, err := r.Append(entryOf(KindReportFiled, "2026-03-02", noVersion)); err == nil {
		t.Fatal("a report against a list with no version was accepted")
	}

	badOutcome := base
	badOutcome.TestedTo = []ListRef{{Key: fixtureListKey, Version: fixtureVersion}}
	badOutcome.Outcome = "mostly fine"
	if _, err := r.Append(entryOf(KindReportFiled, "2026-03-02", badOutcome)); err == nil {
		t.Fatal("a report with a made-up outcome was accepted")
	}

	backwards := base
	backwards.TestedTo = []ListRef{{Key: fixtureListKey, Version: fixtureVersion}}
	backwards.ExpiresOn = MustParseDate("2026-02-01")
	if _, err := r.Append(entryOf(KindReportFiled, "2026-03-02", backwards)); err == nil {
		t.Fatal("a report that expired before it was issued was accepted")
	}
}

func TestAnOrderNeedsAWindowAndTheListsTheBuyerNamed(t *testing.T) {
	r := New()
	good := Payload{OrderRef: "PO-1", Buyer: "A Brand", From: MustParseDate("2026-04-01"),
		To: MustParseDate("2026-05-01"), HeldTo: []ListRef{{Key: fixtureListKey, Version: fixtureVersion}}}

	noWindow := good
	noWindow.From = Date{}
	if _, err := r.Append(entryOf(KindOrderOpened, "2026-03-20", noWindow)); err == nil {
		t.Fatal("an order with no production window was accepted")
	}

	backwards := good
	backwards.From, backwards.To = good.To, good.From
	if _, err := r.Append(entryOf(KindOrderOpened, "2026-03-20", backwards)); err == nil {
		t.Fatal("an order whose window ends before it starts was accepted")
	}

	noLists := good
	noLists.HeldTo = nil
	if _, err := r.Append(entryOf(KindOrderOpened, "2026-03-20", noLists)); err == nil {
		t.Fatal("an order that names no list was accepted")
	}

	// A buyer may well name a list the factory has not loaded. That is not a
	// refused entry: it is the loudest row on the board later.
	mustAppend(t, r, entryOf(KindOrderOpened, "2026-03-20", good))
	order, ok := r.Order("PO-1")
	if !ok || len(order.HeldTo) != 1 {
		t.Fatalf("the order did not project: %v", order)
	}
	if _, loaded := r.List(order.HeldTo[0]); loaded {
		t.Fatal("a list nobody loaded is somehow loaded")
	}
}

func TestAChemicalCannotGoOnAnOrderTwiceOrOnAnOrderThatIsNotThere(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	mustAppend(t, r, entryOf(KindOrderOpened, "2026-03-20", Payload{
		OrderRef: "PO-1", Buyer: "A Brand", From: MustParseDate("2026-04-01"), To: MustParseDate("2026-05-01"),
		HeldTo: []ListRef{{Key: fixtureListKey, Version: fixtureVersion}}}))

	mustAppend(t, r, entryOf(KindOrderChemical, "2026-03-21", Payload{OrderRef: "PO-1", ChemicalID: "red-rb"}))
	if _, err := r.Append(entryOf(KindOrderChemical, "2026-03-22", Payload{OrderRef: "PO-1", ChemicalID: "red-rb"})); err == nil {
		t.Fatal("the same chemical went on the same order twice")
	}
	if _, err := r.Append(entryOf(KindOrderChemical, "2026-03-22", Payload{OrderRef: "PO-9", ChemicalID: "red-rb"})); err == nil {
		t.Fatal("a chemical went onto an order that does not exist")
	}
	if _, err := r.Append(entryOf(KindOrderChemical, "2026-03-22", Payload{OrderRef: "PO-1", ChemicalID: "nope"})); err == nil {
		t.Fatal("a chemical that is not on the register went onto an order")
	}
}

func TestConfirmingAListThatIsNotLoadedIsRefused(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, false)
	if _, err := r.Append(entryOf(KindListConfirmed, "2026-02-02", Payload{
		ListKey: fixtureListKey, ListVersion: "some-other-version", ListSource: "x"})); err == nil {
		t.Fatal("a version that was never loaded was confirmed")
	}
	if _, err := r.Append(entryOf(KindListConfirmed, "2026-02-02", Payload{
		ListKey: fixtureListKey, ListVersion: fixtureVersion})); err == nil {
		t.Fatal("a list was confirmed without saying what it was confirmed against")
	}
	mustAppend(t, r, entryOf(KindListConfirmed, "2026-02-02", Payload{
		ListKey: fixtureListKey, ListVersion: fixtureVersion, ListSource: "the PDF the buyer sent"}))
	list, _ := r.List(ListRef{Key: fixtureListKey, Version: fixtureVersion})
	if !list.Confirmed || list.ConfirmedBy != "A. Storekeeper" {
		t.Fatalf("the confirmation did not project: %+v", list)
	}
}

func TestTwoVersionsOfOneListBothStayLoaded(t *testing.T) {
	r := New()
	loadFixtureList(t, r, "fixture-v1", true)
	loadFixtureList(t, r, "fixture-v2", true)
	if got := len(r.ListVersions(fixtureListKey)); got != 2 {
		t.Fatalf("%d versions are loaded, want 2", got)
	}
	// The register board uses the most recently loaded version and says so.
	reqs := r.CurrentRequirements()
	if len(reqs) != 1 || reqs[0].Ref.Version != "fixture-v2" {
		t.Fatalf("the current requirement is %+v", reqs)
	}
}

func TestShortCodesAreNormalised(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	mustAppend(t, r, entryOf(KindChemicalAdded, "2026-03-01", Payload{
		ChemicalID: "  Red  RB ", TradeName: "Everzol Red RB"}))
	if _, ok := r.Chemical("red-rb"); !ok {
		t.Fatalf("the code was not normalised: %+v", r.Chemicals())
	}
}
