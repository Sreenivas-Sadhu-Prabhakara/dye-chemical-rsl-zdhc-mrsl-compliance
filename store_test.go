package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/dye-chemical-rsl-zdhc-mrsl-compliance/internal/chem"
)

func tempStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return store, path
}

func listEntry() chem.Entry {
	return chem.Entry{Kind: chem.KindListLoaded, EventOn: chem.MustParseDate("2026-02-01"), By: "A. Storekeeper",
		Payload: chem.Payload{ListKey: "buyer-list", ListName: "Example buyer list (a fixture)",
			ListVersion: "fixture-v1", ListSource: "the fixture in this repository",
			Substances: []chem.Substance{{Name: "Fixture substance A", CAS: "7732-18-5", Limit: "not detected"}}}}
}

func TestOpeningAFileThatIsNotThereLeavesNothingBehind(t *testing.T) {
	store, path := tempStore(t)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the data file was created just by opening it")
	}
	store.Read(func(r *chem.Register) {
		if len(r.Entries) != 0 {
			t.Fatal("a new register is not empty")
		}
	})
}

func TestAppendSavesAtomicallyAndOwnerOnly(t *testing.T) {
	store, path := tempStore(t)
	if _, err := store.Append(listEntry()); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("the register is saved as %o; it holds a factory's suppliers and reports", mode)
	}
	// No temporary files left behind.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("a temporary file was left behind: %s", e.Name())
		}
	}
}

func TestAReopenedRegisterStillVerifies(t *testing.T) {
	store, path := tempStore(t)
	if _, err := store.Append(listEntry()); err != nil {
		t.Fatal(err)
	}
	chemical := chem.Entry{Kind: chem.KindChemicalAdded, EventOn: chem.MustParseDate("2026-03-01"),
		By: "A. Storekeeper", Payload: chem.Payload{ChemicalID: "red-rb", TradeName: "Everzol Red RB", CAS: "7664-93-9"}}
	if _, err := store.Append(chemical); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *chem.Register) {
		if len(r.Entries) != 2 {
			t.Fatalf("%d entries came back", len(r.Entries))
		}
		if breaks := r.Verify(); len(breaks) != 0 {
			t.Fatalf("the chain does not survive a round trip through the file: %v", breaks)
		}
		if c, ok := r.Chemical("red-rb"); !ok || c.CAS != "7664-93-9" {
			t.Fatalf("the projection did not come back: %+v", c)
		}
	})
}

func TestARegisterThatWillNotParseRefusesToStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(path, []byte(`{"entries": [ this is not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenStore(path)
	if err == nil {
		t.Fatal("a broken data file started as an empty register, which looks exactly like a factory that has entered nothing")
	}
	if !strings.Contains(err.Error(), "it is your register") {
		t.Fatalf("the error does not tell the operator to keep the file: %v", err)
	}
}

func TestAnEmptyFileIsAnEmptyRegister(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Fatalf("an empty file should start as an empty register: %v", err)
	}
}

func TestARefusedEntryChangesNothingOnDisk(t *testing.T) {
	store, path := tempStore(t)
	if _, err := store.Append(listEntry()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	bad := chem.Entry{Kind: chem.KindChemicalAdded, EventOn: chem.MustParseDate("2026-03-01"),
		By: "A. Storekeeper", Payload: chem.Payload{ChemicalID: "red-rb", TradeName: "X", CAS: "7732-18-4"}}
	if _, err := store.Append(bad); err == nil {
		t.Fatal("a chemical with a broken CAS number was saved")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("a refused entry changed the file")
	}
}

func TestTheFactorysDetailsAreSettingsNotEvidence(t *testing.T) {
	store, path := tempStore(t)
	if err := store.SetFactory(chem.Factory{Name: "A Dye House", Locality: "Tiruppur", Market: "IN"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var loaded chem.Register
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	if loaded.Factory.Name != "A Dye House" {
		t.Fatalf("the factory did not save: %+v", loaded.Factory)
	}
	if len(loaded.Entries) != 0 {
		t.Fatal("changing a setting wrote a row into the evidence chain")
	}
}
