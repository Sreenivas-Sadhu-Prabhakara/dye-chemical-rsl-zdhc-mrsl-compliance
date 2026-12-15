package chem

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Register is the whole of the tool's state: the factory's own details and the
// append-only chain. Everything else in this file is a projection — a view
// built by replaying the chain from the first row — so there is no stored
// inventory, no stored list of current reports and no stored count anywhere
// that could drift away from what the entries actually say.
type Register struct {
	Factory Factory `json:"factory"`
	Entries []Entry `json:"entries"`
}

// Factory is who the register belongs to. It is settings, not evidence, so it
// is not part of the chain.
type Factory struct {
	Name     string `json:"name"`
	Locality string `json:"locality"`
	Market   string `json:"market"` // "IN", "PH" or anything the operator types
}

// New starts an empty register.
func New() *Register {
	return &Register{Entries: []Entry{}}
}

// Normalise fixes up a file loaded from disk so the rest of the package can
// assume slices are non-nil.
func (r *Register) Normalise() {
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
}

// Verify re-walks the hash chain. See VerifyChain.
func (r *Register) Verify() []ChainBreak { return VerifyChain(r.Entries) }

// Append validates an entry, stamps it, chains it and adds it to the register.
// It is the only way anything gets into this tool. There is no update and no
// delete.
func (r *Register) Append(in Entry) (Entry, error) {
	r.Normalise()

	kind, err := ParseKind(string(in.Kind))
	if err != nil {
		return Entry{}, err
	}
	in.Kind = kind
	in.By = strings.TrimSpace(in.By)
	in.Reason = strings.TrimSpace(in.Reason)

	if in.EventOn.Zero() {
		return Entry{}, fmt.Errorf("every entry needs the date the thing happened on — the day the drum arrived, the day the report was issued — recorded separately from the day it is being typed in")
	}
	if DaysBetween(Today(), in.EventOn) > 1 {
		return Entry{}, fmt.Errorf("%s is in the future: an entry records something that has happened", in.EventOn)
	}
	if in.By == "" {
		return Entry{}, fmt.Errorf("every entry needs the name of whoever recorded it")
	}

	if err := r.checkSupersedes(&in); err != nil {
		return Entry{}, err
	}
	if err := r.validatePayload(&in); err != nil {
		return Entry{}, err
	}

	// Stamped here, never taken from the caller: the recording time is the
	// one fact in the row the operator does not get to choose.
	in.Seq = len(r.Entries) + 1
	in.RecordedAt = time.Now().UTC().Truncate(time.Second)
	in.HashForm = HashFormV1
	in.PrevHash = ""
	if len(r.Entries) > 0 {
		in.PrevHash = r.Entries[len(r.Entries)-1].Hash
	}
	digest, err := in.Digest()
	if err != nil {
		return Entry{}, err
	}
	in.Hash = digest

	r.Entries = append(r.Entries, in)
	return in, nil
}

func (r *Register) checkSupersedes(in *Entry) error {
	if in.Kind == KindRetraction && in.Supersedes == 0 {
		return fmt.Errorf("a retraction has to name the entry it withdraws")
	}
	if in.Supersedes == 0 {
		return nil
	}
	if in.Supersedes < 1 || in.Supersedes > len(r.Entries) {
		return fmt.Errorf("there is no entry %d in this register to supersede", in.Supersedes)
	}
	target := r.Entries[in.Supersedes-1]
	if in.Reason == "" {
		return fmt.Errorf("a correction has to say why entry %d is being superseded — the original stays in the register and the reason is what an auditor reads", in.Supersedes)
	}
	if in.Kind != KindRetraction && in.Kind != target.Kind {
		return fmt.Errorf("entry %d is a %s, so it can only be superseded by another %s or withdrawn by a retraction", in.Supersedes, target.Kind, target.Kind)
	}
	for _, existing := range r.Entries {
		if existing.Supersedes == in.Supersedes {
			return fmt.Errorf("entry %d has already been superseded by entry %d", in.Supersedes, existing.Seq)
		}
	}
	return nil
}

func (r *Register) validatePayload(in *Entry) error {
	p := &in.Payload
	p.ListKey = slug(p.ListKey)
	p.ChemicalID = slug(p.ChemicalID)
	p.OrderRef = strings.TrimSpace(p.OrderRef)
	p.ListVersion = strings.TrimSpace(p.ListVersion)

	if p.CAS != "" || in.Kind == KindChemicalAdded {
		canonical, err := ParseCAS(p.CAS)
		if err != nil {
			return err
		}
		p.CAS = canonical
	}

	switch in.Kind {
	case KindRetraction:
		return nil

	case KindListLoaded:
		if p.ListKey == "" || strings.TrimSpace(p.ListName) == "" {
			return fmt.Errorf("a loaded list needs a short key and the name of the list as it is published")
		}
		if p.ListVersion == "" {
			return fmt.Errorf("a loaded list needs the version printed on your copy: a restricted substance list without its version is not something a verdict can name")
		}
		for i := range p.Substances {
			s := &p.Substances[i]
			s.Name = strings.TrimSpace(s.Name)
			s.Limit = strings.TrimSpace(s.Limit)
			s.Note = strings.TrimSpace(s.Note)
			if s.Name == "" && s.CAS == "" {
				return fmt.Errorf("line %d of this list has neither a substance name nor a CAS number", i+1)
			}
			canonical, err := ParseCAS(s.CAS)
			if err != nil {
				return fmt.Errorf("line %d of this list: %w", i+1, err)
			}
			s.CAS = canonical
		}
		return nil

	case KindListConfirmed:
		if _, ok := r.projectLists()[listID(p.ListKey, p.ListVersion)]; !ok {
			return fmt.Errorf("no list %s has been loaded, so there is nothing to confirm", ListRef{Key: p.ListKey, Version: p.ListVersion})
		}
		if strings.TrimSpace(p.ListSource) == "" {
			return fmt.Errorf("say where this copy came from — the document, portal or licence you transcribed it from — because that is what the confirmation is about")
		}
		return nil

	case KindChemicalAdded:
		if p.ChemicalID == "" {
			return fmt.Errorf("a chemical needs a short code to be referred to by")
		}
		if strings.TrimSpace(p.TradeName) == "" {
			return fmt.Errorf("a chemical needs the trade name on the drum")
		}
		if in.Supersedes == 0 {
			if _, taken := r.projectChemicals()[p.ChemicalID]; taken {
				return fmt.Errorf("%q is already on the register: a chemical is never edited, so correct it with an entry that supersedes the original", p.ChemicalID)
			}
		}
		return nil

	case KindReportFiled:
		if err := r.needChemical(p.ChemicalID); err != nil {
			return err
		}
		if strings.TrimSpace(p.ReportNumber) == "" || strings.TrimSpace(p.Lab) == "" {
			return fmt.Errorf("a report needs its number and the laboratory or certifier that issued it")
		}
		if p.IssuedOn.Zero() {
			return fmt.Errorf("a report needs the date it was issued")
		}
		if !p.ExpiresOn.Zero() && p.ExpiresOn.Before(p.IssuedOn) {
			return fmt.Errorf("this report expires on %s, before it was issued on %s", p.ExpiresOn, p.IssuedOn)
		}
		switch strings.ToLower(strings.TrimSpace(p.Outcome)) {
		case "pass", "fail":
			p.Outcome = strings.ToLower(strings.TrimSpace(p.Outcome))
		default:
			return fmt.Errorf("a report either passed or failed against the list it names: %q is neither", p.Outcome)
		}
		if len(p.TestedTo) == 0 {
			return fmt.Errorf("a report has to name which list, at which version, it was tested against — a report against nothing in particular clears nothing")
		}
		loaded := r.projectLists()
		keys := map[string]bool{}
		for _, l := range loaded {
			keys[l.Key] = true
		}
		for i := range p.TestedTo {
			p.TestedTo[i].Key = slug(p.TestedTo[i].Key)
			p.TestedTo[i].Version = strings.TrimSpace(p.TestedTo[i].Version)
			if p.TestedTo[i].Key == "" || p.TestedTo[i].Version == "" {
				return fmt.Errorf("each list a report was tested against needs both the list and the version printed on the report")
			}
			if !keys[p.TestedTo[i].Key] {
				return fmt.Errorf("the report names list %q, which you have not loaded — load your copy of it first, so the verdict can say which version it was checked against", p.TestedTo[i].Key)
			}
		}
		return nil

	case KindDeclaration:
		if err := r.needChemical(p.ChemicalID); err != nil {
			return err
		}
		if strings.TrimSpace(p.Claim) == "" || strings.TrimSpace(p.ClaimedBy) == "" {
			return fmt.Errorf("a declaration needs the words of the claim and the name of whoever made it: it is somebody's statement, and this register records whose")
		}
		return nil

	case KindProgrammeStatus:
		if err := r.needChemical(p.ChemicalID); err != nil {
			return err
		}
		if strings.TrimSpace(p.Programme) == "" || strings.TrimSpace(p.Level) == "" {
			return fmt.Errorf("a programme status needs the programme named on the paper and the level exactly as it is written there")
		}
		return nil

	case KindOrderOpened:
		if p.OrderRef == "" || strings.TrimSpace(p.Buyer) == "" {
			return fmt.Errorf("an order needs its reference and the buyer's name")
		}
		if p.From.Zero() || p.To.Zero() {
			return fmt.Errorf("an order needs the production window it will be dyed in: a report that lapses inside that window does not cover the order")
		}
		if p.To.Before(p.From) {
			return fmt.Errorf("this production window ends on %s, before it starts on %s", p.To, p.From)
		}
		if len(p.HeldTo) == 0 {
			return fmt.Errorf("an order needs the lists this buyer holds you to, at the versions they named")
		}
		for i := range p.HeldTo {
			p.HeldTo[i].Key = slug(p.HeldTo[i].Key)
			p.HeldTo[i].Version = strings.TrimSpace(p.HeldTo[i].Version)
			if p.HeldTo[i].Key == "" || p.HeldTo[i].Version == "" {
				return fmt.Errorf("each list a buyer holds you to needs both the list and the version they named")
			}
		}
		if in.Supersedes == 0 {
			if _, taken := r.projectOrders()[p.OrderRef]; taken {
				return fmt.Errorf("order %q is already open: correct it with an entry that supersedes the original", p.OrderRef)
			}
		}
		return nil

	case KindOrderChemical:
		if _, ok := r.projectOrders()[p.OrderRef]; !ok {
			return fmt.Errorf("there is no order %q on the register", p.OrderRef)
		}
		if err := r.needChemical(p.ChemicalID); err != nil {
			return err
		}
		for _, existing := range r.liveEntries() {
			if existing.Kind == KindOrderChemical && existing.Payload.OrderRef == p.OrderRef && existing.Payload.ChemicalID == p.ChemicalID {
				return fmt.Errorf("%s is already on order %s", p.ChemicalID, p.OrderRef)
			}
		}
		return nil
	}
	return fmt.Errorf("%q is not something this register records", in.Kind)
}

func (r *Register) needChemical(id string) error {
	if id == "" {
		return fmt.Errorf("this entry has to name the chemical it is about")
	}
	if _, ok := r.projectChemicals()[id]; !ok {
		return fmt.Errorf("there is no chemical %q on the register", id)
	}
	return nil
}

// ---------- the projections ----------

// Chemical is one dye, auxiliary, pigment or finish as the chain leaves it.
type Chemical struct {
	ID           string            `json:"id"`
	TradeName    string            `json:"tradeName"`
	ChemicalName string            `json:"chemicalName"`
	CAS          string            `json:"cas"`
	Supplier     string            `json:"supplier"`
	Form         string            `json:"form"`
	Location     string            `json:"location"`
	Seq          int               `json:"seq"`
	AddedOn      Date              `json:"addedOn"`
	RecordedAt   time.Time         `json:"recordedAt"`
	CorrectedOf  int               `json:"correctedOf,omitempty"`
	Reports      []Report          `json:"reports"`
	Declarations []Declaration     `json:"declarations"`
	Programmes   []ProgrammeStatus `json:"programmes"`
	Orders       []string          `json:"orders"`
}

// Report is a laboratory or certification report as filed.
type Report struct {
	Seq        int       `json:"seq"`
	Number     string    `json:"number"`
	Lab        string    `json:"lab"`
	TestedTo   []ListRef `json:"testedTo"`
	IssuedOn   Date      `json:"issuedOn"`
	ExpiresOn  Date      `json:"expiresOn"`
	Outcome    string    `json:"outcome"`
	Kept       string    `json:"kept"`
	RecordedAt time.Time `json:"recordedAt"`
}

// Declaration is a supplier's own written claim about a chemical. It is never
// a clearance and the tool never treats it as one.
type Declaration struct {
	Seq       int    `json:"seq"`
	Claim     string `json:"claim"`
	ClaimedBy string `json:"claimedBy"`
	On        Date   `json:"on"`
}

// ProgrammeStatus is a conformance level transcribed from a third-party
// programme's certificate or portal record, exactly as it is written there.
type ProgrammeStatus struct {
	Seq       int    `json:"seq"`
	Programme string `json:"programme"`
	Level     string `json:"level"`
	Reference string `json:"reference"`
	On        Date   `json:"on"`
	ExpiresOn Date   `json:"expiresOn"`
}

// LoadedList is the factory's own copy of a restricted substance list, stamped
// with the name, version and date it was loaded under.
type LoadedList struct {
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Version     string      `json:"version"`
	Issuer      string      `json:"issuer"`
	Source      string      `json:"source"`
	Dated       Date        `json:"dated"`
	LoadedOn    Date        `json:"loadedOn"`
	RecordedAt  time.Time   `json:"recordedAt"`
	Seq         int         `json:"seq"`
	Substances  []Substance `json:"substances"`
	Confirmed   bool        `json:"confirmed"`
	ConfirmedBy string      `json:"confirmedBy"`
	ConfirmedOn Date        `json:"confirmedOn"`
}

// Ref names this list at this version.
func (l LoadedList) Ref() ListRef { return ListRef{Key: l.Key, Version: l.Version} }

// Order is a buyer's order with its production window.
type Order struct {
	Ref       string    `json:"ref"`
	Buyer     string    `json:"buyer"`
	From      Date      `json:"from"`
	To        Date      `json:"to"`
	HeldTo    []ListRef `json:"heldTo"`
	Seq       int       `json:"seq"`
	OpenedOn  Date      `json:"openedOn"`
	Chemicals []string  `json:"chemicals"`
}

// supersededBy maps the sequence number of every entry that has been replaced
// or withdrawn to the entry that did it.
func (r *Register) supersededBy() map[int]int {
	out := map[int]int{}
	for _, e := range r.Entries {
		if e.Supersedes != 0 {
			out[e.Supersedes] = e.Seq
		}
	}
	return out
}

// liveEntries are the entries that still stand: everything that has not been
// superseded by a correction or withdrawn by a retraction. The superseded rows
// are still in the register and still shown in the audit trail — they are just
// not what the current picture is built from.
func (r *Register) liveEntries() []Entry {
	dead := r.supersededBy()
	out := make([]Entry, 0, len(r.Entries))
	for _, e := range r.Entries {
		if _, gone := dead[e.Seq]; gone {
			continue
		}
		if e.Kind == KindRetraction {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Superseded reports, for the audit trail, which entries no longer stand and
// what replaced them.
func (r *Register) Superseded() map[int]int { return r.supersededBy() }

func (r *Register) projectChemicals() map[string]*Chemical {
	out := map[string]*Chemical{}
	for _, e := range r.liveEntries() {
		p := e.Payload
		switch e.Kind {
		case KindChemicalAdded:
			out[p.ChemicalID] = &Chemical{
				ID: p.ChemicalID, TradeName: p.TradeName, ChemicalName: p.ChemicalName,
				CAS: p.CAS, Supplier: p.Supplier, Form: p.Form, Location: p.Location,
				Seq: e.Seq, AddedOn: e.EventOn, RecordedAt: e.RecordedAt, CorrectedOf: e.Supersedes,
				Reports: []Report{}, Declarations: []Declaration{}, Programmes: []ProgrammeStatus{},
				Orders: []string{},
			}
		case KindReportFiled:
			if c := out[p.ChemicalID]; c != nil {
				c.Reports = append(c.Reports, Report{
					Seq: e.Seq, Number: p.ReportNumber, Lab: p.Lab, TestedTo: p.TestedTo,
					IssuedOn: p.IssuedOn, ExpiresOn: p.ExpiresOn, Outcome: p.Outcome,
					Kept: p.Kept, RecordedAt: e.RecordedAt,
				})
			}
		case KindDeclaration:
			if c := out[p.ChemicalID]; c != nil {
				c.Declarations = append(c.Declarations, Declaration{
					Seq: e.Seq, Claim: p.Claim, ClaimedBy: p.ClaimedBy, On: e.EventOn,
				})
			}
		case KindProgrammeStatus:
			if c := out[p.ChemicalID]; c != nil {
				c.Programmes = append(c.Programmes, ProgrammeStatus{
					Seq: e.Seq, Programme: p.Programme, Level: p.Level,
					Reference: p.Reference, On: e.EventOn, ExpiresOn: p.ExpiresOn,
				})
			}
		case KindOrderChemical:
			if c := out[p.ChemicalID]; c != nil {
				c.Orders = append(c.Orders, p.OrderRef)
			}
		}
	}
	return out
}

func listID(key, version string) string { return key + "\x00" + version }

func (r *Register) projectLists() map[string]*LoadedList {
	out := map[string]*LoadedList{}
	for _, e := range r.liveEntries() {
		p := e.Payload
		switch e.Kind {
		case KindListLoaded:
			substances := p.Substances
			if substances == nil {
				substances = []Substance{}
			}
			out[listID(p.ListKey, p.ListVersion)] = &LoadedList{
				Key: p.ListKey, Name: p.ListName, Version: p.ListVersion,
				Issuer: p.ListIssuer, Source: p.ListSource, Dated: p.ListDated,
				LoadedOn: e.EventOn, RecordedAt: e.RecordedAt, Seq: e.Seq,
				Substances: substances,
			}
		case KindListConfirmed:
			if l := out[listID(p.ListKey, p.ListVersion)]; l != nil {
				l.Confirmed = true
				l.ConfirmedBy = e.By
				l.ConfirmedOn = e.EventOn
				if strings.TrimSpace(p.ListSource) != "" {
					l.Source = p.ListSource
				}
			}
		}
	}
	return out
}

func (r *Register) projectOrders() map[string]*Order {
	out := map[string]*Order{}
	for _, e := range r.liveEntries() {
		p := e.Payload
		switch e.Kind {
		case KindOrderOpened:
			out[p.OrderRef] = &Order{
				Ref: p.OrderRef, Buyer: p.Buyer, From: p.From, To: p.To,
				HeldTo: p.HeldTo, Seq: e.Seq, OpenedOn: e.EventOn, Chemicals: []string{},
			}
		case KindOrderChemical:
			if o := out[p.OrderRef]; o != nil {
				o.Chemicals = append(o.Chemicals, p.ChemicalID)
			}
		}
	}
	return out
}

// Chemicals is the storeroom register, in the order the chemicals were added.
func (r *Register) Chemicals() []Chemical {
	projected := r.projectChemicals()
	out := make([]Chemical, 0, len(projected))
	for _, c := range projected {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// Chemical finds one by its short code.
func (r *Register) Chemical(id string) (Chemical, bool) {
	c, ok := r.projectChemicals()[slug(id)]
	if !ok {
		return Chemical{}, false
	}
	return *c, true
}

// Lists is every loaded list version, newest-loaded last.
func (r *Register) Lists() []LoadedList {
	projected := r.projectLists()
	out := make([]LoadedList, 0, len(projected))
	for _, l := range projected {
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// List finds one loaded list version.
func (r *Register) List(ref ListRef) (LoadedList, bool) {
	l, ok := r.projectLists()[listID(slug(ref.Key), strings.TrimSpace(ref.Version))]
	if !ok {
		return LoadedList{}, false
	}
	return *l, true
}

// ListVersions is every version of one list key that has been loaded.
func (r *Register) ListVersions(key string) []LoadedList {
	key = slug(key)
	out := []LoadedList{}
	for _, l := range r.Lists() {
		if l.Key == key {
			out = append(out, l)
		}
	}
	return out
}

// Orders is every open order.
func (r *Register) Orders() []Order {
	projected := r.projectOrders()
	out := make([]Order, 0, len(projected))
	for _, o := range projected {
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// Order finds one order by its reference.
func (r *Register) Order(ref string) (Order, bool) {
	o, ok := r.projectOrders()[strings.TrimSpace(ref)]
	if !ok {
		return Order{}, false
	}
	return *o, true
}

// slug normalises a short code: lower case, spaces and underscores to hyphens,
// nothing else changed. Short codes are typed by people and matched by machine.
func slug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return strings.Trim(s, "-")
}
