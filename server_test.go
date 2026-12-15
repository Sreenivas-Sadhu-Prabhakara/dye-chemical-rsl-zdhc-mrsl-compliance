package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/dye-chemical-rsl-zdhc-mrsl-compliance/internal/chem"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, _ := tempStore(t)
	var ui fs.FS = fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>test</title>")}}
	return NewServer(store, ui)
}

func do(t *testing.T, s *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else if raw, ok := body.(string); ok {
		reader = bytes.NewReader([]byte(raw))
	} else {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	request := httptest.NewRequest(method, target, reader)
	recorder := httptest.NewRecorder()
	s.ServeHTTP(recorder, request)
	return recorder
}

func decode[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(recorder.Body.Bytes(), &out); err != nil {
		t.Fatalf("could not read the response (%d): %v\n%s", recorder.Code, err, recorder.Body.String())
	}
	return out
}

func post(t *testing.T, s *Server, entry chem.Entry) chem.Entry {
	t.Helper()
	recorder := do(t, s, "POST", "/api/entry", entry)
	if recorder.Code != http.StatusOK {
		t.Fatalf("appending a %s came back %d: %s", entry.Kind, recorder.Code, recorder.Body.String())
	}
	return decode[chem.Entry](t, recorder)
}

func seed(t *testing.T, s *Server) {
	t.Helper()
	post(t, s, listEntry())
	post(t, s, chem.Entry{Kind: chem.KindListConfirmed, EventOn: chem.MustParseDate("2026-02-02"), By: "A. Manager",
		Payload: chem.Payload{ListKey: "buyer-list", ListVersion: "fixture-v1",
			ListSource: "checked line by line against the PDF the buyer sent"}})
	post(t, s, chem.Entry{Kind: chem.KindChemicalAdded, EventOn: chem.MustParseDate("2026-03-01"), By: "A. Storekeeper",
		Payload: chem.Payload{ChemicalID: "red-rb", TradeName: "Everzol Red RB", CAS: "7664-93-9", Supplier: "Supplier Co"}})
	post(t, s, chem.Entry{Kind: chem.KindReportFiled, EventOn: chem.MustParseDate("2026-03-02"), By: "A. Manager",
		Payload: chem.Payload{ChemicalID: "red-rb", ReportNumber: "R-1", Lab: "A Test House",
			TestedTo: []chem.ListRef{{Key: "buyer-list", Version: "fixture-v1"}},
			IssuedOn: chem.MustParseDate("2026-03-01"), ExpiresOn: chem.MustParseDate("2027-03-01"),
			Outcome: "pass", Kept: "cabinet 2"}})
	post(t, s, chem.Entry{Kind: chem.KindOrderOpened, EventOn: chem.MustParseDate("2026-03-20"), By: "A. Manager",
		Payload: chem.Payload{OrderRef: "PO-1", Buyer: "A Brand",
			From: chem.MustParseDate("2026-07-01"), To: chem.MustParseDate("2026-08-31"),
			HeldTo: []chem.ListRef{{Key: "buyer-list", Version: "fixture-v1"}}}})
	post(t, s, chem.Entry{Kind: chem.KindOrderChemical, EventOn: chem.MustParseDate("2026-03-21"), By: "A. Storekeeper",
		Payload: chem.Payload{OrderRef: "PO-1", ChemicalID: "red-rb"}})
}

func TestStateOnAnEmptyRegisterShipsNoListContent(t *testing.T) {
	s := testServer(t)
	recorder := do(t, s, "GET", "/api/state", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d", recorder.Code)
	}
	state := decode[stateResponse](t, recorder)
	if len(state.Lists) != 0 || len(state.Chemicals) != 0 {
		t.Fatal("something shipped in an empty register")
	}
	if len(state.Instruments) == 0 {
		t.Fatal("the named instruments are not offered")
	}
	// The instruments are names and cautions only — never substances.
	body := recorder.Body.String()
	for _, mustNotAppear := range []string{"substances\":[{", "mg/kg"} {
		if strings.Contains(body, mustNotAppear) {
			t.Fatalf("the state response carries list content: %q", mustNotAppear)
		}
	}
	if state.PackLayout.Disclosure == "" {
		t.Fatal("the pack layout is not disclosed to the interface")
	}
}

func TestTheWholeFlowThroughTheAPI(t *testing.T) {
	s := testServer(t)
	seed(t, s)

	gate := decode[chem.Gate](t, do(t, s, "GET", "/api/gate?order=PO-1&asOf=2026-06-01", nil))
	if gate.Decision != chem.DecisionEvidenceComplete {
		t.Fatalf("the gate is %q: %s", gate.Decision, gate.Statement)
	}

	// The same order, asked about a day after the report runs out.
	later := decode[chem.Gate](t, do(t, s, "GET", "/api/gate?order=PO-1&asOf=2027-03-02", nil))
	if later.Decision != chem.DecisionBlocked {
		t.Fatalf("the gate on an expired report is %q", later.Decision)
	}

	board := decode[chem.Board](t, do(t, s, "GET", "/api/board?asOf=2026-06-01", nil))
	if board.Counts.Cleared != 1 || board.Counts.Total != 1 {
		t.Fatalf("the board counts are %+v", board.Counts)
	}

	pack := decode[chem.Pack](t, do(t, s, "GET", "/api/pack?order=PO-1&asOf=2026-06-01", nil))
	if !pack.Complete || pack.Stamp != chem.StampComplete {
		t.Fatalf("the pack is %q / complete=%v / %s", pack.Stamp, pack.Complete, pack.Refusal)
	}

	sheet := do(t, s, "GET", "/api/pack.txt?order=PO-1&asOf=2026-06-01", nil)
	if !strings.Contains(sheet.Body.String(), "this tool's own working layout") {
		t.Fatal("the printed pack does not disclose its layout")
	}
	if got := sheet.Header().Get("Content-Disposition"); !strings.Contains(got, "compliance-pack.txt") {
		t.Fatalf("the download is named %q", got)
	}
}

func TestTheBoardWithNoListLoadedDoesNotReadAsAPass(t *testing.T) {
	s := testServer(t)
	post(t, s, chem.Entry{Kind: chem.KindChemicalAdded, EventOn: chem.MustParseDate("2026-03-01"), By: "A. Storekeeper",
		Payload: chem.Payload{ChemicalID: "red-rb", TradeName: "Everzol Red RB"}})

	board := decode[chem.Board](t, do(t, s, "GET", "/api/board", nil))
	if board.Counts.Cleared != 0 || board.Counts.Unassessed != 1 {
		t.Fatalf("the counts are %+v", board.Counts)
	}
	if !strings.Contains(board.Headline, "No restricted substance list has been loaded") {
		t.Fatalf("the headline is %q", board.Headline)
	}
}

func TestABadCASIsRefusedAtTheAPI(t *testing.T) {
	s := testServer(t)
	recorder := do(t, s, "POST", "/api/entry", chem.Entry{Kind: chem.KindChemicalAdded,
		EventOn: chem.MustParseDate("2026-03-01"), By: "A. Storekeeper",
		Payload: chem.Payload{ChemicalID: "red-rb", TradeName: "X", CAS: "7732-18-4"}})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "check digit") {
		t.Fatalf("the error does not explain itself: %s", recorder.Body.String())
	}
}

func TestAnInventedKindIsRefused(t *testing.T) {
	s := testServer(t)
	recorder := do(t, s, "POST", "/api/entry", map[string]any{
		"kind": "chemical-deleted", "eventOn": "2026-03-01", "by": "x", "payload": map[string]any{}})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestTheCallerCannotSetTheChainOrTheRecordingTime(t *testing.T) {
	s := testServer(t)
	entry := listEntry()
	entry.Seq = 99
	entry.Hash = "deadbeef"
	entry.PrevHash = "deadbeef"
	entry.HashForm = "something-else"
	saved := post(t, s, entry)

	if saved.Seq != 1 {
		t.Fatalf("the caller set the sequence number: %d", saved.Seq)
	}
	if saved.PrevHash != "" || saved.Hash == "deadbeef" {
		t.Fatalf("the caller set the chain: %+v", saved)
	}
	if saved.HashForm != chem.HashFormV1 {
		t.Fatalf("the hash form is %q", saved.HashForm)
	}
	state := decode[stateResponse](t, do(t, s, "GET", "/api/state", nil))
	if len(state.ChainBreaks) != 0 {
		t.Fatalf("the chain does not verify: %v", state.ChainBreaks)
	}
}

func TestParsingATranscribedListDoesNotWriteAnything(t *testing.T) {
	s := testServer(t)
	file := "substance,cas,limit_as_printed,note\nFixture substance A,7732-18-5,not detected,\n"
	out := decode[parseListResponse](t, do(t, s, "POST", "/api/parse-list", file))
	if len(out.Substances) != 1 {
		t.Fatalf("%d substances came back", len(out.Substances))
	}
	state := decode[stateResponse](t, do(t, s, "GET", "/api/state", nil))
	if len(state.Entries) != 0 {
		t.Fatal("parsing a list wrote into the register")
	}
}

func TestATransposedCASInAnUploadedListFailsTheUpload(t *testing.T) {
	s := testServer(t)
	file := "substance,cas,limit_as_printed,note\nFixture substance A,7732-18-5,x,\nFixture substance B,7723-18-5,y,\n"
	recorder := do(t, s, "POST", "/api/parse-list", file)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "line 3") {
		t.Fatalf("the error does not name the line: %s", recorder.Body.String())
	}
}

func TestTheCASCheckerAnswersTheForm(t *testing.T) {
	s := testServer(t)
	good := decode[casResponse](t, do(t, s, "GET", "/api/cas?number=7732-18-5", nil))
	if !good.Valid || good.Canonical != "7732-18-5" {
		t.Fatalf("got %+v", good)
	}
	bad := decode[casResponse](t, do(t, s, "GET", "/api/cas?number=7723-18-5", nil))
	if bad.Valid || !strings.Contains(bad.Note, "check digit") {
		t.Fatalf("got %+v", bad)
	}
	none := decode[casResponse](t, do(t, s, "GET", "/api/cas?number=", nil))
	if none.Valid {
		t.Fatal("an empty CAS number came back valid")
	}
	if !strings.Contains(none.Note, "nothing can be matched against a list by identity") {
		t.Fatalf("the note reads %q", none.Note)
	}
}

func TestTheExportsComeBackAsFiles(t *testing.T) {
	s := testServer(t)
	seed(t, s)
	for _, path := range []string{
		"/api/pack.csv?order=PO-1", "/api/inventory.csv", "/api/register.csv",
		"/api/list.csv?key=buyer-list&version=fixture-v1", "/api/list-template.csv",
	} {
		recorder := do(t, s, "GET", path, nil)
		if recorder.Code != http.StatusOK {
			t.Errorf("%s came back %d", path, recorder.Code)
			continue
		}
		if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/csv") {
			t.Errorf("%s came back as %q", path, got)
		}
		if recorder.Body.Len() == 0 {
			t.Errorf("%s came back empty", path)
		}
	}
	missing := do(t, s, "GET", "/api/list.csv?key=buyer-list&version=not-loaded", nil)
	if missing.Code != http.StatusNotFound {
		t.Errorf("a list that is not loaded came back %d", missing.Code)
	}
}

func TestAMissingOrderIsAnErrorAndNotAnEmptyGate(t *testing.T) {
	s := testServer(t)
	if got := do(t, s, "GET", "/api/gate?order=PO-404", nil).Code; got != http.StatusNotFound {
		t.Fatalf("got %d", got)
	}
	if got := do(t, s, "GET", "/api/gate", nil).Code; got != http.StatusBadRequest {
		t.Fatalf("a gate with no order came back %d", got)
	}
}

func TestABadAsOfDateIsRefusedRatherThanTreatedAsToday(t *testing.T) {
	s := testServer(t)
	if got := do(t, s, "GET", "/api/board?asOf=2026-02-30", nil).Code; got != http.StatusBadRequest {
		t.Fatalf("got %d", got)
	}
}

func TestTheFactorySettingsRoundTrip(t *testing.T) {
	s := testServer(t)
	recorder := do(t, s, "PUT", "/api/factory", chem.Factory{Name: "A Dye House", Locality: "Tiruppur", Market: "IN"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d: %s", recorder.Code, recorder.Body.String())
	}
	state := decode[stateResponse](t, recorder)
	if state.Factory.Name != "A Dye House" {
		t.Fatalf("got %+v", state.Factory)
	}
}

func TestSecurityHeadersAreSetOnEveryResponse(t *testing.T) {
	s := testServer(t)
	recorder := do(t, s, "GET", "/api/state", nil)
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := recorder.Header().Get(header); got != want {
			t.Errorf("%s is %q, want %q", header, got, want)
		}
	}
}
