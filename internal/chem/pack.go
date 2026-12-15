package chem

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// THE COMPLIANCE PACK LAYOUT LIVES HERE AND NOWHERE ELSE.
//
// Nobody prescribes this layout. ZDHC does not publish one, no brand's chemical
// management programme publishes one, and no standard we could find sets out
// what a dye house's chemical compliance pack must contain or in what order. So
// the layout below — the columns of the CSV, the sections of the printed sheet
// — is this tool's own working layout, invented here to be useful, and it is
// disclosed as exactly that on the pack itself, in the interface, in the README
// and on the explainer page.
//
// Keeping it in one file is the point. When a buyer sends a template of their
// own, this is the only file anybody has to change, and nothing anywhere else
// in the tool has quietly made its own assumption about what a pack looks like.
const (
	// PackLayoutName and PackLayoutVersion are printed on every pack.
	PackLayoutName    = "Open MSME dye & chemical compliance pack"
	PackLayoutVersion = "working layout v1"

	// PackLayoutDisclosure is the sentence that goes on the pack, in the
	// interface and in the documentation, word for word.
	PackLayoutDisclosure = "This layout is this tool's own working layout. It is not a prescribed form: no brand, auditing body or standard publishes a required layout for a chemical compliance pack. Check it against whatever your buyer or auditor actually asks for before you send it."
)

// Stamp is the state the pack goes out in. A pack that is short of anything
// says so across the top, and the words "complete" and "compliant" are not
// interchangeable here: the strongest thing this tool will ever print is that
// the evidence it was given is complete as recorded.
type Stamp string

const (
	StampIncomplete Stamp = "DRAFT — INCOMPLETE"
	StampUnverified Stamp = "DRAFT — LISTS NOT CONFIRMED"
	StampComplete   Stamp = "COMPLETE AS RECORDED"
)

// Pack is everything a compliance pack says.
type Pack struct {
	LayoutName    string       `json:"layoutName"`
	LayoutVersion string       `json:"layoutVersion"`
	Disclosure    string       `json:"disclosure"`
	Factory       Factory      `json:"factory"`
	Order         *Order       `json:"order"`
	AsOf          Date         `json:"asOf"`
	Board         Board        `json:"board"`
	Stamp         Stamp        `json:"stamp"`
	Complete      bool         `json:"complete"`
	Refusal       string       `json:"refusal"`
	ChainBreaks   []ChainBreak `json:"chainBreaks"`
	Entries       int          `json:"entries"`
}

// Pack assembles the pack for an order, or for the whole register when
// orderRef is empty.
func (r *Register) Pack(orderRef string, asOf Date) (Pack, error) {
	pack := Pack{
		LayoutName:    PackLayoutName,
		LayoutVersion: PackLayoutVersion,
		Disclosure:    PackLayoutDisclosure,
		Factory:       r.Factory,
		AsOf:          asOf,
		ChainBreaks:   r.Verify(),
		Entries:       len(r.Entries),
	}

	if strings.TrimSpace(orderRef) == "" {
		pack.Board = r.Board(asOf)
	} else {
		gate, err := r.Gate(orderRef, asOf)
		if err != nil {
			return Pack{}, err
		}
		order := gate.Order
		pack.Order = &order
		pack.Board = gate.Board
	}

	unverified := 0
	for _, req := range pack.Board.Requirements {
		if req.Loaded != nil && !req.Loaded.Confirmed {
			unverified++
		}
	}

	// The refusal. A pack with an unassessed chemical in it is not a pack that
	// may describe itself as complete, whatever else is right about it.
	switch {
	case pack.Board.Counts.Unassessed > 0:
		pack.Stamp = StampIncomplete
		pack.Refusal = fmt.Sprintf("This pack is NOT complete: %s not been checked against a restricted substance list at all. An unassessed chemical is not a cleared chemical, and this pack will not present itself as finished while one is on it.",
			plural(pack.Board.Counts.Unassessed, "chemical has", "chemicals have"))
	case pack.Board.Counts.Restricted > 0:
		pack.Stamp = StampIncomplete
		pack.Refusal = fmt.Sprintf("This pack is NOT complete: %s restricted on a loaded list or failed a report.",
			plural(pack.Board.Counts.Restricted, "chemical is", "chemicals are"))
	case pack.Board.Counts.Expired > 0:
		pack.Stamp = StampIncomplete
		pack.Refusal = fmt.Sprintf("This pack is NOT complete: %s no current report against the version in question.",
			plural(pack.Board.Counts.Expired, "chemical has", "chemicals have"))
	case len(pack.Board.Requirements) == 0:
		pack.Stamp = StampIncomplete
		pack.Refusal = "This pack is NOT complete: no restricted substance list has been loaded, so nothing on it has been checked against anything."
	case pack.Board.Counts.Total == 0:
		pack.Stamp = StampIncomplete
		pack.Refusal = "This pack is NOT complete: there are no chemicals on it."
	case len(pack.ChainBreaks) > 0:
		pack.Stamp = StampIncomplete
		pack.Refusal = fmt.Sprintf("This pack is NOT complete: the register's own hash chain does not verify — %s. Do not send this until the register has been looked at.",
			plural(len(pack.ChainBreaks), "one row does not agree with itself", "rows do not agree with themselves"))
	case unverified > 0:
		pack.Stamp = StampUnverified
		pack.Refusal = fmt.Sprintf("%s loaded into this tool but never confirmed against the published document. Every verdict resting on it is your own transcription. Confirm the list, or send this marked as a draft.",
			plural(unverified, "One list version was", "More than one list version was"))
	default:
		pack.Stamp = StampComplete
		pack.Complete = true
	}
	return pack, nil
}

// WritePackText writes the printable pack. The section order is part of the
// layout this file owns.
func WritePackText(w io.Writer, pack Pack) error {
	b := &strings.Builder{}
	line := func(format string, args ...any) { fmt.Fprintf(b, format+"\n", args...) }
	rule := func() { line("%s", strings.Repeat("-", 78)) }

	line("%s", strings.ToUpper(PackLayoutName))
	line("%s · %s", PackLayoutVersion, string(pack.Stamp))
	rule()
	line("Factory       %s", orDash(pack.Factory.Name))
	line("Locality      %s", orDash(pack.Factory.Locality))
	line("As of         %s", pack.AsOf)
	line("Register      %d entries, hash chain %s", pack.Entries, chainWord(pack.ChainBreaks))
	if pack.Order != nil {
		line("Order         %s for %s", pack.Order.Ref, pack.Order.Buyer)
		line("Production    %s to %s", pack.Order.From, pack.Order.To)
	} else {
		line("Scope         the whole chemical register, against the most recently loaded version of each list")
	}
	line("")
	if pack.Refusal != "" {
		line("** %s", pack.Refusal)
		line("")
	}
	line("%s", pack.Board.Headline)
	line("")

	rule()
	line("1. THE LISTS THESE CHEMICALS WERE CHECKED AGAINST")
	rule()
	if len(pack.Board.Requirements) == 0 {
		line("None. No restricted substance list has been loaded into this tool.")
		line("Nothing below has been checked against anything.")
	}
	for _, req := range pack.Board.Requirements {
		if req.Loaded == nil {
			line("%s", req.Ref)
			line("    NOT LOADED — required (%s) but no copy of it is in this tool.", req.Source)
			line("")
			continue
		}
		l := *req.Loaded
		line("%s  (%s)", l.Name, l.Version)
		line("    issued by     %s", orDash(l.Issuer))
		line("    list dated    %s", orDash(l.Dated.String()))
		line("    your copy     loaded %s from: %s", l.LoadedOn, orDash(l.Source))
		line("    substances    %d transcribed by you", len(l.Substances))
		if l.Confirmed {
			line("    confirmed     yes, by %s on %s", orDash(l.ConfirmedBy), l.ConfirmedOn)
		} else {
			line("    confirmed     NO — not confirmed against the published document")
		}
		line("    required      %s", req.Source)
		line("")
	}

	rule()
	line("2. EVERY CHEMICAL, AND WHAT IT WAS CHECKED AGAINST")
	rule()
	if len(pack.Board.Rows) == 0 {
		line("No chemicals. This is not a clean result.")
	}
	for _, row := range pack.Board.Rows {
		line("%s", row.TradeName)
		line("    code          %s", row.ChemicalID)
		line("    CAS           %s", orDash(row.CAS))
		line("    supplier      %s", orDash(row.Supplier))
		line("    status        %s", row.Status.Label())
		for _, f := range row.Findings {
			line("    against %s", f.Ref)
			line("        %s", wrap(f.Detail, 66, "        "))
			if f.ReportNumber != "" {
				line("        report    %s from %s, issued %s", f.ReportNumber, f.ReportLab, f.ReportIssued)
				line("        expiry    %s", expiryWord(f))
			}
			if f.ListLoaded && !f.ListConfirmed {
				line("        list      UNCONFIRMED copy")
			}
		}
		for _, note := range row.Notes {
			line("    note          %s", wrap(note, 62, "                  "))
		}
		line("")
	}

	rule()
	line("3. THE COUNT")
	rule()
	c := pack.Board.Counts
	line("chemicals on this pack                                  %4d", c.Total)
	line("restricted, or failed a report                          %4d", c.Restricted)
	line("UNASSESSED — never checked against a list               %4d", c.Unassessed)
	line("report expired, missing, or against another version     %4d", c.Expired)
	line("cleared against a named list version                    %4d", c.Cleared)
	line("")
	if len(pack.Board.Blockers) > 0 {
		line("What stands between this pack and a complete one:")
		for _, blocker := range pack.Board.Blockers {
			line("  - %s", wrap(blocker, 70, "    "))
		}
		line("")
	}

	rule()
	line("4. WHAT THIS PACK IS NOT")
	rule()
	line("%s", wrap(PackLayoutDisclosure, 78, ""))
	line("")
	line("%s", wrap("This pack reports what is in this register and nothing else. A chemical that was never entered cannot appear on it. Absence from a restricted substance list is not clearance: only a laboratory report against a named version of that list clears anything, and the laboratory, not this tool, decides whether a result meets a limit.", 78, ""))
	line("")
	line("%s", wrap("This tool ships no restricted substance data of any kind. Every list in section 1 was loaded and transcribed by the factory from its own copy of the published or licensed document. It is not a certificate of compliance and it makes nobody compliant.", 78, ""))

	_, err := io.WriteString(w, b.String())
	return err
}

// packCSVHeader is the column order of the CSV form of the pack. One row per
// chemical per list version checked, plus one row for a chemical that was
// checked against nothing at all.
var packCSVHeader = []string{
	"pack_layout", "pack_layout_version", "pack_stamp", "as_of",
	"order_ref", "buyer", "production_from", "production_to",
	"chemical_code", "trade_name", "chemical_name", "cas", "supplier", "form", "storeroom_location",
	"list_key", "list_version", "list_name", "list_loaded", "list_confirmed", "list_loaded_on", "list_dated",
	"status", "outcome", "detail",
	"report_number", "report_lab", "report_issued", "report_expires", "expiry_state", "days_left", "days_elapsed",
}

// WritePackCSV writes the pack as one row per finding.
func WritePackCSV(w io.Writer, pack Pack) error {
	out := csv.NewWriter(w)
	if err := out.Write(packCSVHeader); err != nil {
		return err
	}
	orderRef, buyer, from, to := "", "", "", ""
	if pack.Order != nil {
		orderRef, buyer = pack.Order.Ref, pack.Order.Buyer
		from, to = pack.Order.From.String(), pack.Order.To.String()
	}
	for _, row := range pack.Board.Rows {
		chemical := []string{row.ChemicalID, row.TradeName, row.ChemicalName, row.CAS, row.Supplier, row.Form, row.Location}
		if len(row.Findings) == 0 {
			record := append([]string{PackLayoutName, PackLayoutVersion, string(pack.Stamp), pack.AsOf.String(),
				orderRef, buyer, from, to}, chemical...)
			record = append(record, "", "", "", "false", "false", "", "",
				string(row.Status), string(OutcomeListNotLoaded), row.Headline, "", "", "", "", "", "", "")
			if err := out.Write(record); err != nil {
				return err
			}
			continue
		}
		for _, f := range row.Findings {
			record := append([]string{PackLayoutName, PackLayoutVersion, string(pack.Stamp), pack.AsOf.String(),
				orderRef, buyer, from, to}, chemical...)
			record = append(record,
				f.Ref.Key, f.Ref.Version, f.ListName,
				strconv.FormatBool(f.ListLoaded), strconv.FormatBool(f.ListConfirmed),
				f.ListLoadedOn.String(), f.ListDated.String(),
				string(f.Status), string(f.Outcome), f.Detail,
				f.ReportNumber, f.ReportLab, f.ReportIssued.String(), f.ReportExpires.String(),
				string(f.Expiry.State), intOrBlank(f.Expiry.DaysLeft, f.Expiry.State == ExpiryCurrent || f.Expiry.State == ExpiryInWindow),
				intOrBlank(f.Expiry.DaysElapsed, f.Expiry.State == ExpiryExpired))
			if err := out.Write(record); err != nil {
				return err
			}
		}
	}
	out.Flush()
	return out.Error()
}

// WriteInventoryCSV writes the storeroom register itself — every chemical with
// its supplier, its reports and its declarations — which is the other half of
// what an auditor asks for.
func WriteInventoryCSV(w io.Writer, chemicals []Chemical) error {
	out := csv.NewWriter(w)
	header := []string{"chemical_code", "trade_name", "chemical_name", "cas", "supplier", "form",
		"storeroom_location", "recorded_event_date", "reports", "declarations", "programme_status", "orders"}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, c := range chemicals {
		reports := []string{}
		for _, r := range c.Reports {
			expiry := r.ExpiresOn.String()
			if expiry == "" {
				expiry = "no expiry recorded"
			}
			refs := []string{}
			for _, ref := range r.TestedTo {
				refs = append(refs, ref.String())
			}
			reports = append(reports, fmt.Sprintf("%s (%s) vs %s: %s, expires %s",
				r.Number, r.Lab, strings.Join(refs, " + "), r.Outcome, expiry))
		}
		declarations := []string{}
		for _, d := range c.Declarations {
			declarations = append(declarations, fmt.Sprintf("%s claims %q on %s (a claim, not a test)", d.ClaimedBy, d.Claim, d.On))
		}
		programmes := []string{}
		for _, p := range c.Programmes {
			programmes = append(programmes, fmt.Sprintf("%s: %s (as transcribed)", p.Programme, p.Level))
		}
		if err := out.Write([]string{c.ID, c.TradeName, c.ChemicalName, c.CAS, c.Supplier, c.Form,
			c.Location, c.AddedOn.String(), strings.Join(reports, " | "),
			strings.Join(declarations, " | "), strings.Join(programmes, " | "),
			strings.Join(c.Orders, " ")}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func intOrBlank(n int, show bool) string {
	if !show {
		return ""
	}
	return strconv.Itoa(n)
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—  (not recorded)"
	}
	return s
}

func chainWord(breaks []ChainBreak) string {
	if len(breaks) == 0 {
		return "verifies"
	}
	return fmt.Sprintf("DOES NOT VERIFY (%d %s)", len(breaks), plural(len(breaks), "break", "breaks"))
}

func expiryWord(f Finding) string {
	if f.Expiry.Note != "" {
		return f.Expiry.Note
	}
	if f.ReportExpires.Zero() {
		return "no expiry recorded"
	}
	return f.ReportExpires.String()
}

// wrap breaks a long sentence onto further lines with the given indent, so the
// printed pack stays inside a sheet of paper.
func wrap(text string, width int, indent string) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}
	var b strings.Builder
	lineLen := 0
	for i, word := range words {
		if lineLen > 0 && lineLen+1+len(word) > width {
			b.WriteString("\n" + indent)
			lineLen = 0
		} else if i > 0 {
			b.WriteByte(' ')
			lineLen++
		}
		b.WriteString(word)
		lineLen += len(word)
	}
	return b.String()
}
