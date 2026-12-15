package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/dye-chemical-rsl-zdhc-mrsl-compliance/internal/chem"
)

// maxBodyBytes caps every request body. A transcribed restricted substance list
// of a few thousand lines is well inside this.
const maxBodyBytes = 8 << 20 // 8 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/gate", s.handleGate)
	s.mux.HandleFunc("GET /api/gate-chemical", s.handleGateChemical)
	s.mux.HandleFunc("GET /api/pack", s.handlePack)
	s.mux.HandleFunc("GET /api/pack.txt", s.handlePackText)
	s.mux.HandleFunc("GET /api/pack.csv", s.handlePackCSV)
	s.mux.HandleFunc("GET /api/inventory.csv", s.handleInventoryCSV)
	s.mux.HandleFunc("GET /api/register.csv", s.handleRegisterCSV)
	s.mux.HandleFunc("GET /api/list.csv", s.handleListCSV)
	s.mux.HandleFunc("GET /api/list-template.csv", s.handleListTemplate)
	s.mux.HandleFunc("GET /api/cas", s.handleCAS)

	// One write path. Everything that changes the register is an entry.
	s.mux.HandleFunc("POST /api/entry", s.handleAppend)
	// Parsing a transcribed list does not write anything: the substances come
	// back to the interface, which then posts them as a list-loaded entry.
	s.mux.HandleFunc("POST /api/parse-list", s.handleParseList)
	s.mux.HandleFunc("PUT /api/factory", s.handlePutFactory)
}

// ---------- reads ----------

type stateResponse struct {
	Today       chem.Date         `json:"today"`
	DataFile    string            `json:"dataFile"`
	Factory     chem.Factory      `json:"factory"`
	Lists       []chem.LoadedList `json:"lists"`
	Chemicals   []chem.Chemical   `json:"chemicals"`
	Orders      []chem.Order      `json:"orders"`
	Entries     []chem.Entry      `json:"entries"`
	Superseded  map[int]int       `json:"superseded"`
	ChainBreaks []chem.ChainBreak `json:"chainBreaks"`
	Kinds       []chem.Kind       `json:"kinds"`
	Instruments []instrument      `json:"instruments"`
	PackLayout  packLayout        `json:"packLayout"`
}

// instrument is a real, named instrument the operator may be held to, offered
// as a STARTING POINT FOR A KEY AND A NAME AND NOTHING ELSE. Not one substance,
// CAS number, limit or version number is shipped with any of them: the version
// is typed in from the copy the factory was actually given, and the content is
// loaded by the factory.
type instrument struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Issuer  string `json:"issuer"`
	What    string `json:"what"`
	Caution string `json:"caution"`
}

type packLayout struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	Disclosure string `json:"disclosure"`
}

func knownInstruments() []instrument {
	return []instrument{
		{
			Key:     "zdhc-mrsl",
			Name:    "ZDHC Manufacturing Restricted Substances List (MRSL)",
			Issuer:  "ZDHC (Roadmap to Zero Programme)",
			What:    "Restricts substances in the chemical formulations a factory uses in production, as opposed to residues in the finished article. It is published in versions, and a brand holds you to a particular one.",
			Caution: "The MRSL is ZDHC's own document and is not reproduced here. Load your own copy and type the version printed on it. Nothing in this tool asserts what is on it.",
		},
		{
			Key:     "brand-rsl",
			Name:    "Buyer's own Restricted Substances List (RSL)",
			Issuer:  "the brand",
			What:    "A brand's own list of substances restricted in the finished product, usually revised yearly and usually sent as part of the manual or the purchase terms.",
			Caution: "Every brand's RSL is different and most are confidential to their suppliers. Load the one you were sent, and record which revision it is.",
		},
		{
			Key:     "reach-svhc",
			Name:    "REACH candidate list of substances of very high concern",
			Issuer:  "the European Chemicals Agency, under Regulation (EC) No 1907/2006",
			What:    "A published list of substances identified as being of very high concern. It is added to roughly twice a year, so the version — the date of the update — is the whole point.",
			Caution: "Published and freely readable, which is exactly why it must be loaded from the current published list rather than from memory: it changes about twice a year and this tool holds no copy.",
		},
		{
			Key:     "azo-amines",
			Name:    "Azo colourant restriction — the listed aromatic amines",
			Issuer:  "Annex XVII to Regulation (EC) No 1907/2006 in the EU; national law and Indian Standards in India",
			What:    "Azo colourants that can release certain listed aromatic amines are restricted. The amines are a specific enumerated set in the instrument, and testing is by a published method.",
			Caution: "The enumerated amines are NOT in this tool. Take them from the instrument your buyer holds you to — the consolidated annex, or the Indian instrument — and load them as a list of their own.",
		},
		{
			Key:     "oeko-tex-100",
			Name:    "STANDARD 100 by OEKO-TEX",
			Issuer:  "the OEKO-TEX Association",
			What:    "A product certification with its own limit values, revised annually. A certificate names the products it covers and prints its own validity date.",
			Caution: "A certificate is evidence about the article, not a restricted substance list. Record it as a report against the certificate number and the validity printed on it.",
		},
	}
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:       chem.Today(),
		DataFile:    s.store.Path(),
		Lists:       []chem.LoadedList{},
		Chemicals:   []chem.Chemical{},
		Orders:      []chem.Order{},
		Entries:     []chem.Entry{},
		Kinds:       chem.AllKinds(),
		Instruments: knownInstruments(),
		PackLayout: packLayout{
			Name:       chem.PackLayoutName,
			Version:    chem.PackLayoutVersion,
			Disclosure: chem.PackLayoutDisclosure,
		},
	}
	s.store.Read(func(register *chem.Register) {
		out.Factory = register.Factory
		out.Lists = append(out.Lists, register.Lists()...)
		out.Chemicals = append(out.Chemicals, register.Chemicals()...)
		out.Orders = append(out.Orders, register.Orders()...)
		out.Entries = append(out.Entries, register.Entries...)
		out.Superseded = register.Superseded()
		out.ChainBreaks = register.Verify()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var board chem.Board
	s.store.Read(func(register *chem.Register) { board = register.Board(asOf) })
	writeJSON(w, http.StatusOK, board)
}

func (s *Server) handleGate(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	orderRef := strings.TrimSpace(r.URL.Query().Get("order"))
	if orderRef == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which order? the gate is answered against one order's production window and the versions that buyer named"))
		return
	}
	var gate chem.Gate
	var gateErr error
	s.store.Read(func(register *chem.Register) { gate, gateErr = register.Gate(orderRef, asOf) })
	if gateErr != nil {
		writeError(w, http.StatusNotFound, gateErr)
		return
	}
	writeJSON(w, http.StatusOK, gate)
}

type gateChemicalResponse struct {
	Order      chem.Order      `json:"order"`
	Assessment chem.Assessment `json:"assessment"`
}

func (s *Server) handleGateChemical(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	query := r.URL.Query()
	var out gateChemicalResponse
	var gateErr error
	s.store.Read(func(register *chem.Register) {
		out.Assessment, out.Order, gateErr = register.GateChemical(
			strings.TrimSpace(query.Get("order")), strings.TrimSpace(query.Get("chemical")), asOf)
	})
	if gateErr != nil {
		writeError(w, http.StatusNotFound, gateErr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) pack(r *http.Request) (chem.Pack, error) {
	asOf, err := asOfParam(r)
	if err != nil {
		return chem.Pack{}, err
	}
	orderRef := strings.TrimSpace(r.URL.Query().Get("order"))
	var pack chem.Pack
	var packErr error
	s.store.Read(func(register *chem.Register) { pack, packErr = register.Pack(orderRef, asOf) })
	return pack, packErr
}

func (s *Server) handlePack(w http.ResponseWriter, r *http.Request) {
	pack, err := s.pack(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, pack)
}

func (s *Server) handlePackText(w http.ResponseWriter, r *http.Request) {
	pack, err := s.pack(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="compliance-pack.txt"`)
	_ = chem.WritePackText(w, pack)
}

func (s *Server) handlePackCSV(w http.ResponseWriter, r *http.Request) {
	pack, err := s.pack(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="compliance-pack.csv"`)
	_ = chem.WritePackCSV(w, pack)
}

func (s *Server) handleInventoryCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="chemical-inventory.csv"`)
	s.store.Read(func(register *chem.Register) {
		_ = chem.WriteInventoryCSV(w, register.Chemicals())
	})
}

func (s *Server) handleRegisterCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="chemical-register-entries.csv"`)
	s.store.Read(func(register *chem.Register) {
		_ = chem.WriteRegisterCSV(w, register)
	})
}

func (s *Server) handleListCSV(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	ref := chem.ListRef{Key: query.Get("key"), Version: query.Get("version")}
	var list chem.LoadedList
	found := false
	s.store.Read(func(register *chem.Register) { list, found = register.List(ref) })
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("%s is not loaded in this tool", ref))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="restricted-list.csv"`)
	_ = chem.WriteListCSV(w, list)
}

func (s *Server) handleListTemplate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="restricted-list.csv"`)
	_ = chem.WriteSubstanceTemplateCSV(w)
}

type casResponse struct {
	Given     string `json:"given"`
	Canonical string `json:"canonical"`
	Valid     bool   `json:"valid"`
	Note      string `json:"note"`
}

// handleCAS checks one CAS number. The interface calls it as the operator types
// so a transposed number is caught at the form rather than in the register.
func (s *Server) handleCAS(w http.ResponseWriter, r *http.Request) {
	given := r.URL.Query().Get("number")
	canonical, err := chem.ParseCAS(given)
	out := casResponse{Given: given, Canonical: canonical}
	switch {
	case err != nil:
		out.Note = err.Error()
	case canonical == "":
		out.Note = "no CAS number given — allowed, because a dye formulation often has none of its own, but then nothing can be matched against a list by identity"
	default:
		out.Valid = true
		out.Note = "the check digit agrees: " + canonical
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) handleAppend(w http.ResponseWriter, r *http.Request) {
	var in chem.Entry
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// The recording time and the chain are the tool's to set, never the
	// caller's. Anything sent in these fields is thrown away.
	in.Seq = 0
	in.RecordedAt = in.RecordedAt.UTC()
	in.PrevHash = ""
	in.Hash = ""
	in.HashForm = ""

	saved, err := s.store.Append(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type parseListResponse struct {
	Substances []chem.Substance `json:"substances"`
	Warnings   []string         `json:"warnings"`
}

func (s *Server) handleParseList(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to read: %w", err))
		return
	}
	substances, warnings, err := chem.ReadSubstanceCSV(strings.NewReader(string(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := parseListResponse{Substances: substances, Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePutFactory(w http.ResponseWriter, r *http.Request) {
	var in chem.Factory
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetFactory(in); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead — "will these reports
// still cover us in March?" — or back to the day an order was dyed.
func asOfParam(r *http.Request) (chem.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return chem.Today(), nil
	}
	parsed, err := chem.ParseDate(raw)
	if err != nil {
		return chem.Date{}, err
	}
	if parsed.Zero() {
		return chem.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
