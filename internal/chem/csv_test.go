package chem

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestTheTemplateShipsWithNobodysListInIt(t *testing.T) {
	var out strings.Builder
	if err := WriteSubstanceTemplateCSV(&out); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(out.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("the template has %d rows; it should be a header and one comment row", len(rows))
	}
	for _, cell := range rows[1] {
		if !strings.HasPrefix(cell, "#") {
			t.Fatalf("the template carries real content: %q", cell)
		}
	}
	// Reading the template back produces nothing, rather than a list with a
	// comment row in it.
	if _, _, err := ReadSubstanceCSV(strings.NewReader(out.String())); err == nil {
		t.Fatal("the empty template loaded as a list")
	}
}

func TestReadingAListTheOperatorTranscribed(t *testing.T) {
	file := `substance,cas,limit_as_printed,note
Fixture substance A,7732-18-5,not detected,from page 4
Fixture substance B,7647-14-5,20 mg/kg,
Fixture substance C with no CAS on the list,,"sum of the listed group, as printed",group entry
`
	substances, warnings, err := ReadSubstanceCSV(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(substances) != 3 {
		t.Fatalf("%d substances read, want 3", len(substances))
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if substances[2].CAS != "" {
		t.Fatal("a line with no CAS number invented one")
	}
	// The limit is text and stays text, exactly as printed.
	if substances[2].Limit != "sum of the listed group, as printed" {
		t.Fatalf("the limit came back as %q", substances[2].Limit)
	}
}

// This is the behaviour that matters most in this file.
func TestOneBadCASNumberFailsTheWholeFile(t *testing.T) {
	file := `substance,cas,limit_as_printed,note
Fixture substance A,7732-18-5,not detected,
Fixture substance B,7723-18-5,20 mg/kg,
Fixture substance C,7647-14-5,not detected,
`
	substances, _, err := ReadSubstanceCSV(strings.NewReader(file))
	if err == nil {
		t.Fatal("a file with a transposed CAS number loaded anyway")
	}
	if len(substances) != 0 {
		t.Fatalf("%d substances were loaded from a refused file", len(substances))
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("the error does not name the line: %v", err)
	}
	if !strings.Contains(err.Error(), "one substance short is worse than no list at all") {
		t.Fatalf("the error does not explain why nothing was loaded: %v", err)
	}
}

func TestAFileWithoutTheColumnsItNeedsIsRefused(t *testing.T) {
	for _, file := range []string{
		"name,number\nA,7732-18-5\n",
		"",
		"substance\nA\n",
	} {
		if _, _, err := ReadSubstanceCSV(strings.NewReader(file)); err == nil {
			t.Errorf("this file was accepted:\n%s", file)
		}
	}
}

func TestBlankAndNamelessLinesAreReportedNotSilentlyDropped(t *testing.T) {
	file := `substance,cas,limit_as_printed,note
Fixture substance A,7732-18-5,not detected,

,,20 mg/kg,a line with a limit and nothing to attach it to
Fixture substance B,7647-14-5,,
`
	substances, warnings, err := ReadSubstanceCSV(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(substances) != 2 {
		t.Fatalf("%d substances, want 2", len(substances))
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "line 4") {
		t.Fatalf("warnings are %v", warnings)
	}
}

func TestColumnOrderAndACaseDifferenceDoNotMatter(t *testing.T) {
	file := "CAS,Note,Substance,Limit_As_Printed\n7732-18-5,x,Fixture substance A,not detected\n"
	substances, _, err := ReadSubstanceCSV(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(substances) != 1 || substances[0].Name != "Fixture substance A" || substances[0].CAS != "7732-18-5" {
		t.Fatalf("got %+v", substances)
	}
}

func TestWritingALoadedListBackOutCarriesItsStamp(t *testing.T) {
	r := New()
	loadFixtureList(t, r, fixtureVersion, true)
	list, _ := r.List(fixtureRef(fixtureVersion))

	var out strings.Builder
	if err := WriteListCSV(&out, list); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"Example buyer list (a fixture)", fixtureVersion, "2026-01-15", "true", "Fixture substance A", "7732-18-5"} {
		if !strings.Contains(text, want) {
			t.Errorf("the exported list does not carry %q:\n%s", want, text)
		}
	}
}
