package chem

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The register is one append-only chain of entries and nothing else. There is
// no edit path and no delete path anywhere in this tool: a chemical received,
// a report filed, a list loaded, a chemical put into a buyer's order — each is
// a row that is written once and never changed.
//
// Why so strict, for a storeroom list? Because this register is the thing a
// brand's auditor reads to decide whether a banned substance could have gone
// into their order, and the question is always historical: what did you know,
// on the day you dyed it? A register that can be tidied up afterwards cannot
// answer that. So a mistake is corrected the way a bound ledger corrects one —
// a new entry that names the entry it supersedes and says why, with both rows
// still there.
//
// Everything the interface shows — the chemical inventory, the loaded lists,
// which reports are current — is DERIVED by replaying the chain (see
// register.go). Nothing is a stored running total.

// HashFormV1 tags the canonical form the hash of an entry is taken over.
//
// The tag is not decoration. If a later version of this tool adds a field to an
// entry and the hash simply covered "the entry", every chain written by every
// earlier version would start verifying as broken the day the field appeared.
// Entries written under v1 keep being hashed under the v1 form for ever; a
// later form gets its own tag and only new entries carry it.
const HashFormV1 = "rsl-entry-v1"

// Kind is what an entry records. The set is closed: an unknown kind is a
// refused entry, not a row with a shrug in it.
type Kind string

const (
	// KindListLoaded is the factory loading its own copy of a restricted
	// substance list it is held to. This tool ships none: see lists.go.
	KindListLoaded Kind = "list-loaded"
	// KindListConfirmed is the operator stating that a loaded list was
	// transcribed from the real published or licensed document, naming it.
	KindListConfirmed Kind = "list-confirmed"
	// KindChemicalAdded is a dye, auxiliary, pigment or finish entering the
	// storeroom register.
	KindChemicalAdded Kind = "chemical-added"
	// KindReportFiled is a laboratory or certification report linked to a
	// chemical, with the list version it was tested against and its expiry.
	KindReportFiled Kind = "report-filed"
	// KindDeclaration is a supplier's own written claim — "free of restricted
	// azo amines", "APEO-free". It is recorded as a claim and never as a
	// clearance.
	KindDeclaration Kind = "declaration-recorded"
	// KindProgrammeStatus is a conformance level transcribed from a
	// third-party programme's certificate or portal record.
	KindProgrammeStatus Kind = "programme-status"
	// KindOrderOpened is a buyer's order with its production window and the
	// lists that buyer holds the factory to.
	KindOrderOpened Kind = "order-opened"
	// KindOrderChemical puts a chemical on an order's bill of chemicals.
	KindOrderChemical Kind = "order-chemical"
	// KindRetraction withdraws an earlier entry — a chemical recorded against
	// the wrong order, a report filed twice — without removing it.
	KindRetraction Kind = "retraction"
)

// AllKinds is the closed set, for validation and for the interface.
func AllKinds() []Kind {
	return []Kind{
		KindListLoaded, KindListConfirmed, KindChemicalAdded, KindReportFiled,
		KindDeclaration, KindProgrammeStatus, KindOrderOpened, KindOrderChemical,
		KindRetraction,
	}
}

// ParseKind checks an incoming kind against the closed set.
func ParseKind(raw string) (Kind, error) {
	candidate := Kind(strings.ToLower(strings.TrimSpace(raw)))
	for _, k := range AllKinds() {
		if k == candidate {
			return k, nil
		}
	}
	return "", fmt.Errorf("%q is not something this register records", raw)
}

// ListRef names one loaded list at one version. A verdict that does not carry
// both is not a verdict anybody can act on, so the two travel together
// everywhere in this tool.
type ListRef struct {
	Key     string `json:"key"`
	Version string `json:"version"`
}

func (r ListRef) String() string {
	if r.Version == "" {
		return r.Key + " (no version recorded)"
	}
	return r.Key + " " + r.Version
}

// Substance is one line the operator transcribed from their own copy of a
// restricted substance list.
//
// Limit is held as TEXT, exactly as it is printed on the operator's own copy,
// whatever shape that takes — a figure with its units, "not detected", or a
// sentence about the sum of a group. It is never parsed into a number and this
// tool never compares a test result against it. The laboratory does that,
// against the list version named on its report; reinterpreting a limit here
// would be inventing one. Nowhere in this repository is a limit attached to a
// real substance or a real list, for the same reason.
type Substance struct {
	Name  string `json:"name"`
	CAS   string `json:"cas"`
	Limit string `json:"limit"`
	Note  string `json:"note"`
}

// Payload carries the body of an entry. One flat shape covers every kind — the
// alternative is an interface that has to be type-switched in the store, the
// canonical form and the projection alike. Which fields are required is
// decided per kind, in register.go, before an entry is ever appended.
type Payload struct {
	// a loaded list
	ListKey     string      `json:"listKey,omitempty"`
	ListName    string      `json:"listName,omitempty"`
	ListVersion string      `json:"listVersion,omitempty"`
	ListIssuer  string      `json:"listIssuer,omitempty"`
	ListSource  string      `json:"listSource,omitempty"`
	ListDated   Date        `json:"listDated,omitempty"`
	Substances  []Substance `json:"substances,omitempty"`

	// a chemical in the storeroom
	ChemicalID   string `json:"chemicalId,omitempty"`
	TradeName    string `json:"tradeName,omitempty"`
	ChemicalName string `json:"chemicalName,omitempty"`
	CAS          string `json:"cas,omitempty"`
	Supplier     string `json:"supplier,omitempty"`
	Form         string `json:"form,omitempty"`
	Location     string `json:"location,omitempty"`

	// a laboratory or certification report
	ReportNumber string    `json:"reportNumber,omitempty"`
	Lab          string    `json:"lab,omitempty"`
	TestedTo     []ListRef `json:"testedTo,omitempty"`
	IssuedOn     Date      `json:"issuedOn,omitempty"`
	ExpiresOn    Date      `json:"expiresOn,omitempty"`
	Outcome      string    `json:"outcome,omitempty"`
	Kept         string    `json:"kept,omitempty"`

	// a supplier's own claim
	Claim     string `json:"claim,omitempty"`
	ClaimedBy string `json:"claimedBy,omitempty"`

	// a third-party programme status, transcribed
	Programme string `json:"programme,omitempty"`
	Level     string `json:"level,omitempty"`
	Reference string `json:"reference,omitempty"`

	// a buyer's order
	OrderRef string    `json:"orderRef,omitempty"`
	Buyer    string    `json:"buyer,omitempty"`
	From     Date      `json:"from,omitempty"`
	To       Date      `json:"to,omitempty"`
	HeldTo   []ListRef `json:"heldTo,omitempty"`
}

// Entry is one row of the register.
//
// RecordedAt and EventOn are deliberately two fields and are labelled as two
// everywhere they are shown. RecordedAt is when this machine wrote the row and
// is set by the tool, never by the caller. EventOn is the date the operator
// asserts the thing happened on — the day the drum was received, the day the
// report was issued — and may be earlier. Collapsing them is how a register
// starts being able to be back-dated.
type Entry struct {
	Seq        int       `json:"seq"`
	Kind       Kind      `json:"kind"`
	RecordedAt time.Time `json:"recordedAt"`
	EventOn    Date      `json:"eventOn"`
	By         string    `json:"by"`
	Supersedes int       `json:"supersedes,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Payload    Payload   `json:"payload"`
	HashForm   string    `json:"hashForm"`
	PrevHash   string    `json:"prevHash"`
	Hash       string    `json:"hash"`
}

// Canonical renders the entry in the exact byte form its hash is taken over.
// Field order is fixed and the form is named at the front, so the same entry
// always produces the same bytes on any machine and in any Go version.
func (e Entry) Canonical() (string, error) {
	switch e.HashForm {
	case HashFormV1, "":
		return canonicalV1(e), nil
	default:
		return "", fmt.Errorf("entry %d was written in hash form %q, which this build does not know how to re-hash", e.Seq, e.HashForm)
	}
}

func canonicalV1(e Entry) string {
	var b strings.Builder
	b.WriteString(HashFormV1)
	b.WriteByte('\n')
	field := func(key, value string) {
		b.WriteString(key)
		b.WriteByte('\x1f')
		b.WriteString(value)
		b.WriteByte('\x1e')
	}
	field("seq", strconv.Itoa(e.Seq))
	field("kind", string(e.Kind))
	// UTC and RFC3339 with nanoseconds: a fixed rendering, independent of the
	// machine's zone, so a register copied between machines still verifies.
	field("recordedAt", e.RecordedAt.UTC().Format(time.RFC3339Nano))
	field("eventOn", e.EventOn.String())
	field("by", e.By)
	field("supersedes", strconv.Itoa(e.Supersedes))
	field("reason", e.Reason)
	field("prevHash", e.PrevHash)

	p := e.Payload
	field("listKey", p.ListKey)
	field("listName", p.ListName)
	field("listVersion", p.ListVersion)
	field("listIssuer", p.ListIssuer)
	field("listSource", p.ListSource)
	field("listDated", p.ListDated.String())
	field("substances", canonicalSubstances(p.Substances))
	field("chemicalId", p.ChemicalID)
	field("tradeName", p.TradeName)
	field("chemicalName", p.ChemicalName)
	field("cas", p.CAS)
	field("supplier", p.Supplier)
	field("form", p.Form)
	field("location", p.Location)
	field("reportNumber", p.ReportNumber)
	field("lab", p.Lab)
	field("testedTo", canonicalRefs(p.TestedTo))
	field("issuedOn", p.IssuedOn.String())
	field("expiresOn", p.ExpiresOn.String())
	field("outcome", p.Outcome)
	field("kept", p.Kept)
	field("claim", p.Claim)
	field("claimedBy", p.ClaimedBy)
	field("programme", p.Programme)
	field("level", p.Level)
	field("reference", p.Reference)
	field("orderRef", p.OrderRef)
	field("buyer", p.Buyer)
	field("from", p.From.String())
	field("to", p.To.String())
	field("heldTo", canonicalRefs(p.HeldTo))
	return b.String()
}

func canonicalSubstances(list []Substance) string {
	parts := make([]string, 0, len(list))
	for _, s := range list {
		parts = append(parts, strings.Join([]string{s.Name, s.CAS, s.Limit, s.Note}, "\x01"))
	}
	return strings.Join(parts, "\x02")
}

func canonicalRefs(list []ListRef) string {
	parts := make([]string, 0, len(list))
	for _, r := range list {
		parts = append(parts, r.Key+"\x01"+r.Version)
	}
	return strings.Join(parts, "\x02")
}

// Digest is the SHA-256 of the canonical form, hex encoded.
func (e Entry) Digest() (string, error) {
	canonical, err := e.Canonical()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:]), nil
}

// ChainBreak says where a chain stopped agreeing with itself.
type ChainBreak struct {
	Seq    int    `json:"seq"`
	Index  int    `json:"index"`
	Reason string `json:"reason"`
}

// VerifyChain re-walks the whole chain and returns every point at which it
// stops agreeing with itself: a row whose own hash does not match its contents,
// a row whose prevHash does not match the row before it, or a sequence number
// out of step.
//
// This is what lets the register be called tamper-evident, and the word is used
// nowhere else in this tool. It is not tamper-proof: anyone who can write the
// data file can rewrite every hash in it. What it gives an auditor is that a
// row changed in place, in a file that was not wholly rebuilt, shows up here
// with its index named.
func VerifyChain(entries []Entry) []ChainBreak {
	breaks := []ChainBreak{}
	previous := ""
	for i, e := range entries {
		if e.Seq != i+1 {
			breaks = append(breaks, ChainBreak{Seq: e.Seq, Index: i,
				Reason: fmt.Sprintf("this is row %d of the register but it is numbered %d", i+1, e.Seq)})
		}
		if e.PrevHash != previous {
			breaks = append(breaks, ChainBreak{Seq: e.Seq, Index: i,
				Reason: fmt.Sprintf("this row follows on from %s but the row before it hashes to %s", shortHash(e.PrevHash), shortHash(previous))})
		}
		digest, err := e.Digest()
		if err != nil {
			breaks = append(breaks, ChainBreak{Seq: e.Seq, Index: i, Reason: err.Error()})
			previous = e.Hash
			continue
		}
		if digest != e.Hash {
			breaks = append(breaks, ChainBreak{Seq: e.Seq, Index: i,
				Reason: fmt.Sprintf("the contents of this row hash to %s but it carries %s — the row has been changed since it was written", shortHash(digest), shortHash(e.Hash))})
		}
		previous = e.Hash
	}
	return breaks
}

func shortHash(h string) string {
	if h == "" {
		return "nothing (the start of the register)"
	}
	if len(h) <= 12 {
		return h
	}
	return h[:12] + "…"
}
