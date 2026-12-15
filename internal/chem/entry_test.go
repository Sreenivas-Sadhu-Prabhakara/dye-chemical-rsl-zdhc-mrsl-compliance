package chem

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCanonicalFormCarriesItsVersionTag(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, false)
	canonical, err := r.Entries[0].Canonical()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(canonical, HashFormV1+"\n") {
		t.Fatalf("the canonical form does not start with its version tag: %q", canonical[:40])
	}
	// An entry written under a form this build does not know must refuse to
	// re-hash rather than quietly hash it under the current rules and report
	// the whole chain as broken.
	future := r.Entries[0]
	future.HashForm = "rsl-entry-v99"
	if _, err := future.Canonical(); err == nil {
		t.Fatal("an unknown hash form was re-hashed anyway")
	}
}

func TestChainVerifiesAndNamesWhereItBreaks(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	fileReport(t, r, "red-rb", "R-1", fixtureVersion, "pass", "2026-03-01", "2027-03-01")

	if breaks := r.Verify(); len(breaks) != 0 {
		t.Fatalf("a register nobody touched does not verify: %v", breaks)
	}

	// This is the whole point of the chain: a row changed in place, in a file
	// somebody edited by hand, is found and its index is named.
	tampered := *r
	tampered.Entries = append([]Entry{}, r.Entries...)
	tampered.Entries[2].Payload.CAS = "7647-14-5"

	breaks := VerifyChain(tampered.Entries)
	if len(breaks) == 0 {
		t.Fatal("a changed row was not detected")
	}
	if breaks[0].Index != 2 || breaks[0].Seq != 3 {
		t.Fatalf("the break was reported at index %d / seq %d, want 2 / 3", breaks[0].Index, breaks[0].Seq)
	}
	if !strings.Contains(breaks[0].Reason, "changed since it was written") {
		t.Fatalf("the reason does not say what happened: %q", breaks[0].Reason)
	}
}

// The same test again, but through the data file: the entry is serialised,
// edited as text the way somebody with a text editor would, and read back.
func TestATamperedDataFileIsCaught(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "7732-18-5")

	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), `"tradeName":"Everzol Red RB"`, `"tradeName":"Everzol Red RB (relabelled)"`, 1)
	if edited == string(raw) {
		t.Fatal("the test did not actually change anything")
	}

	var loaded Register
	if err := json.Unmarshal([]byte(edited), &loaded); err != nil {
		t.Fatal(err)
	}
	breaks := loaded.Verify()
	if len(breaks) != 1 {
		t.Fatalf("expected exactly one break, got %d: %v", len(breaks), breaks)
	}
	if breaks[0].Seq != 3 {
		t.Fatalf("the break is at entry %d, want 3", breaks[0].Seq)
	}
}

func TestAnEntryRemovedFromTheMiddleBreaksTheChain(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	addChemical(t, r, "red-rb", "Everzol Red RB", "")
	addChemical(t, r, "blue-bb", "Everzol Blue BB", "")

	cut := append([]Entry{}, r.Entries[:2]...)
	cut = append(cut, r.Entries[3])
	breaks := VerifyChain(cut)
	if len(breaks) == 0 {
		t.Fatal("deleting a row from the middle went unnoticed")
	}
	found := false
	for _, b := range breaks {
		if strings.Contains(b.Reason, "numbered") || strings.Contains(b.Reason, "follows on from") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the breaks do not describe a missing row: %v", breaks)
	}
}

func TestTheHashCoversEveryFieldOfThePayload(t *testing.T) {
	// If a field were left out of the canonical form, changing it would not
	// break the chain — which is the quiet way a hash chain becomes decorative.
	base := Entry{Kind: KindReportFiled, EventOn: MustParseDate("2026-03-02"), By: "x",
		Payload: Payload{
			ChemicalID: "c", ReportNumber: "R-1", Lab: "L", IssuedOn: MustParseDate("2026-03-01"),
			ExpiresOn: MustParseDate("2027-03-01"), Outcome: "pass", Kept: "k",
			TestedTo: []ListRef{{Key: "l", Version: "v1"}},
		}}
	baseDigest, err := base.Digest()
	if err != nil {
		t.Fatal(err)
	}

	mutations := map[string]func(*Entry){
		"outcome":    func(e *Entry) { e.Payload.Outcome = "fail" },
		"expiry":     func(e *Entry) { e.Payload.ExpiresOn = MustParseDate("2027-03-02") },
		"version":    func(e *Entry) { e.Payload.TestedTo[0].Version = "v2" },
		"report":     func(e *Entry) { e.Payload.ReportNumber = "R-2" },
		"lab":        func(e *Entry) { e.Payload.Lab = "Another Lab" },
		"event date": func(e *Entry) { e.EventOn = MustParseDate("2026-03-03") },
		"recorder":   func(e *Entry) { e.By = "somebody else" },
		"reason":     func(e *Entry) { e.Reason = "slipped in later" },
	}
	for name, mutate := range mutations {
		mutated := base
		mutated.Payload.TestedTo = append([]ListRef{}, base.Payload.TestedTo...)
		mutate(&mutated)
		digest, err := mutated.Digest()
		if err != nil {
			t.Fatal(err)
		}
		if digest == baseDigest {
			t.Errorf("changing the %s did not change the hash", name)
		}
	}
}

func TestSubstanceListIsInsideTheHash(t *testing.T) {
	base := Entry{Kind: KindListLoaded, EventOn: MustParseDate("2026-02-01"), By: "x",
		Payload: Payload{ListKey: "l", ListName: "L", ListVersion: "v1",
			Substances: []Substance{{Name: "A", CAS: "7732-18-5", Limit: "not detected"}}}}
	before, err := base.Digest()
	if err != nil {
		t.Fatal(err)
	}
	// Quietly widening a limit on a loaded list is exactly the change this is
	// here to catch.
	changed := base
	changed.Payload.Substances = []Substance{{Name: "A", CAS: "7732-18-5", Limit: "50 mg/kg"}}
	after, err := changed.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("changing a limit on a loaded list did not change the hash")
	}
}

func TestParseKindRefusesAnythingOutsideTheClosedSet(t *testing.T) {
	if _, err := ParseKind("chemical-deleted"); err == nil {
		t.Fatal("an invented kind was accepted")
	}
	if k, err := ParseKind(" Report-Filed "); err != nil || k != KindReportFiled {
		t.Fatalf("got %q / %v", k, err)
	}
}

func TestListRefAlwaysSaysWhenAVersionIsMissing(t *testing.T) {
	if got := (ListRef{Key: "mrsl"}).String(); !strings.Contains(got, "no version recorded") {
		t.Fatalf("a reference with no version reads %q", got)
	}
}
