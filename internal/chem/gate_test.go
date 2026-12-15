package chem

import (
	"strings"
	"testing"
)

func openOrder(t *testing.T, r *Register, ref string, held []ListRef, from, to string) {
	t.Helper()
	mustAppend(t, r, entryOf(KindOrderOpened, "2026-03-20", Payload{
		OrderRef: ref, Buyer: "A Brand", From: MustParseDate(from), To: MustParseDate(to), HeldTo: held}))
}

func putOnOrder(t *testing.T, r *Register, ref, chemicalID string) {
	t.Helper()
	mustAppend(t, r, entryOf(KindOrderChemical, "2026-03-21", Payload{OrderRef: ref, ChemicalID: chemicalID}))
}

func TestAnEmptyOrderIsNotACheckedOrder(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	openOrder(t, r, "PO-1", []ListRef{fixtureRef(fixtureVersion)}, "2026-07-01", "2026-08-31")

	gate, err := r.Gate("PO-1", asOf)
	if err != nil {
		t.Fatal(err)
	}
	if gate.Decision != DecisionBlocked {
		t.Fatalf("an order with nothing on it is %q", gate.Decision)
	}
	if !strings.Contains(gate.Statement, "not an order that has been checked") {
		t.Fatalf("the statement reads %q", gate.Statement)
	}
}

func TestTheGateIsAnsweredAgainstTheVersionTheBuyerNamed(t *testing.T) {
	r := New()
	loadFixtureList(t, r, "fixture-v1", true)
	loadFixtureList(t, r, "fixture-v2", true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", "fixture-v2", "pass", "2026-03-01", "2027-03-01")

	// The buyer holds the factory to v1. The newest loaded version is v2, and
	// the report is against v2 — which is not what was asked.
	openOrder(t, r, "PO-1", []ListRef{fixtureRef("fixture-v1")}, "2026-07-01", "2026-08-31")
	putOnOrder(t, r, "PO-1", "red-rb")

	gate, err := r.Gate("PO-1", asOf)
	if err != nil {
		t.Fatal(err)
	}
	if gate.Decision != DecisionBlocked {
		t.Fatalf("the gate is %q, want blocked", gate.Decision)
	}
	if gate.Board.Rows[0].Findings[0].Outcome != OutcomeVersionMismatch {
		t.Fatalf("the outcome is %q", gate.Board.Rows[0].Findings[0].Outcome)
	}
	// Meanwhile the register board, which uses the newest loaded version, is
	// happy — the two questions are genuinely different.
	if r.Board(asOf).Counts.Cleared != 1 {
		t.Fatal("the register board should clear this chemical against v2")
	}
}

func TestTheGateBlocksOnAListTheBuyerNamedAndNobodyLoaded(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")
	openOrder(t, r, "PO-1", []ListRef{fixtureRef(fixtureVersion), {Key: "zdhc-mrsl", Version: "the version on the buyer's letter"}},
		"2026-07-01", "2026-08-31")
	putOnOrder(t, r, "PO-1", "red-rb")

	gate, _ := r.Gate("PO-1", asOf)
	if gate.Decision != DecisionBlocked {
		t.Fatalf("the gate is %q", gate.Decision)
	}
	found := false
	for _, blocker := range gate.Board.Blockers {
		if strings.Contains(blocker, "has not been loaded into this tool") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the missing list is not a blocker: %v", gate.Board.Blockers)
	}
}

func TestTheGateBlocksOnAReportThatLapsesInsideTheProductionWindow(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	// Valid today and for another two months — and useless for an order being
	// dyed into September.
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2025-08-01", "2026-08-01")
	openOrder(t, r, "PO-1", []ListRef{fixtureRef(fixtureVersion)}, "2026-07-01", "2026-09-30")
	putOnOrder(t, r, "PO-1", "red-rb")

	gate, _ := r.Gate("PO-1", asOf)
	if gate.Decision != DecisionBlocked {
		t.Fatalf("the gate is %q, want blocked", gate.Decision)
	}
	finding := gate.Board.Rows[0].Findings[0]
	if finding.Outcome != OutcomeExpiresInWindow {
		t.Fatalf("the outcome is %q", finding.Outcome)
	}
	if !strings.Contains(finding.Detail, "2026-09-30") {
		t.Fatalf("the finding does not name the end of the window: %q", finding.Detail)
	}
	// On the register board, with no window in question, the same report is
	// current — and the tool says so without contradicting itself.
	if r.Board(asOf).Counts.Cleared != 1 {
		t.Fatal("the register board should read this report as current")
	}
}

func TestTheGatePassesOnlyWhenEverythingIsThereAndSaysWhatItDoesNotMean(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")
	openOrder(t, r, "PO-1", []ListRef{fixtureRef(fixtureVersion)}, "2026-07-01", "2026-08-31")
	putOnOrder(t, r, "PO-1", "red-rb")

	gate, _ := r.Gate("PO-1", asOf)
	if gate.Decision != DecisionEvidenceComplete {
		t.Fatalf("the gate is %q, want evidence-complete", gate.Decision)
	}
	if strings.Contains(strings.ToLower(gate.Statement), "compliant") {
		t.Fatalf("the statement calls somebody compliant: %q", gate.Statement)
	}
	if !strings.Contains(gate.Statement, "production window 2026-07-01 to 2026-08-31") {
		t.Fatalf("the statement does not name the window: %q", gate.Statement)
	}
	joined := strings.Join(gate.Caveats, " ")
	for _, want := range []string{"never entered cannot appear", "does no concentration arithmetic", "not a certificate of compliance"} {
		if !strings.Contains(joined, want) {
			t.Errorf("the caveats do not say %q: %q", want, joined)
		}
	}
}

func TestTheGateDistinguishesUnverifiedFromComplete(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, false) // loaded, never confirmed
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")
	openOrder(t, r, "PO-1", []ListRef{fixtureRef(fixtureVersion)}, "2026-07-01", "2026-08-31")
	putOnOrder(t, r, "PO-1", "red-rb")

	gate, _ := r.Gate("PO-1", asOf)
	if gate.Decision != DecisionUnverified {
		t.Fatalf("the gate is %q, want evidence-complete-but-unverified", gate.Decision)
	}
	if !strings.Contains(gate.Statement, "your own transcription") {
		t.Fatalf("the statement reads %q", gate.Statement)
	}
}

func TestGateChemicalAnswersBeforeTheDrumIsEverPutOnTheOrder(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "fixture-a", "Drum of fixture substance A", "7732-18-5")
	openOrder(t, r, "PO-1", []ListRef{fixtureRef(fixtureVersion)}, "2026-07-01", "2026-08-31")

	assessment, order, err := r.GateChemical("PO-1", "fixture-a", asOf)
	if err != nil {
		t.Fatal(err)
	}
	if order.Ref != "PO-1" {
		t.Fatalf("the wrong order came back: %v", order)
	}
	if assessment.Status != StatusRestricted {
		t.Fatalf("a listed substance checked before it goes on the order is %q", assessment.Status)
	}
	if _, _, err := r.GateChemical("PO-1", "not-here", asOf); err == nil {
		t.Fatal("a chemical that is not on the register was assessed anyway")
	}
	if _, _, err := r.GateChemical("PO-9", "fixture-a", asOf); err == nil {
		t.Fatal("an order that is not on the register was assessed anyway")
	}
}

func TestGateOnAnOrderThatIsNotThereFailsLoudly(t *testing.T) {
	r := New()
	if _, err := r.Gate("PO-404", asOf); err == nil {
		t.Fatal("a missing order produced a gate rather than an error")
	}
}
