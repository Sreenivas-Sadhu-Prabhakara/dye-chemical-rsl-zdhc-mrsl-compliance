package chem

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// A restricted substance list has hundreds of lines in it. Nobody is typing
// those into a form one at a time, so the factory's own copy comes in as a CSV
// it has made from its own document — and goes out as a template with nothing
// in it but the column names, because this tool ships no list content.

// SubstanceCSVHeader is the template the factory fills in.
var SubstanceCSVHeader = []string{"substance", "cas", "limit_as_printed", "note"}

// WriteSubstanceTemplateCSV writes the empty template: the four column names
// and not one line of anybody's list.
func WriteSubstanceTemplateCSV(w io.Writer) error {
	out := csv.NewWriter(w)
	if err := out.Write(SubstanceCSVHeader); err != nil {
		return err
	}
	// One commented example row, with no real substance in it, so the shape of
	// the limit column is obvious: it is text, copied exactly, never a number.
	if err := out.Write([]string{
		"# the substance name exactly as your list prints it",
		"# its CAS number, if the list gives one",
		"# the limit exactly as printed, as text: 20 mg/kg, not detected, ...",
		"# anything else you want on the line",
	}); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// ReadSubstanceCSV reads the factory's transcription of one restricted
// substance list.
//
// A CAS number that fails its check digit FAILS THE WHOLE FILE. It is tempting
// to skip the bad line with a warning and load the other three hundred, and
// that is precisely the wrong behaviour here: the substance on the skipped line
// is then absent from the list, every chemical is looked up against a list that
// is quietly short of one entry, and the thing the list exists to catch goes
// through. A file that cannot be loaded correctly is not loaded at all.
func ReadSubstanceCSV(r io.Reader) ([]Substance, []string, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	header, err := reader.Read()
	if err == io.EOF {
		return nil, nil, fmt.Errorf("this file is empty")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("this file is not readable as CSV: %w", err)
	}
	columns, err := headerIndex(header, SubstanceCSVHeader[:2])
	if err != nil {
		return nil, nil, err
	}

	warnings := []string{}
	out := []Substance{}
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("this file is not readable as CSV: %w", err)
		}
		// The line number comes from the reader rather than from counting
		// records: a blank line is not a record, and an error that points at
		// the wrong line in a three-hundred-line list is nearly useless.
		lineNo, _ := reader.FieldPos(0)
		if blankRow(row) {
			continue
		}
		name := field(row, columns, "substance")
		if strings.HasPrefix(strings.TrimSpace(name), "#") {
			continue // the template's own comment row
		}
		cas := field(row, columns, "cas")
		canonical, err := ParseCAS(cas)
		if err != nil {
			return nil, nil, fmt.Errorf("line %d: %w — nothing has been loaded, because a list that is one substance short is worse than no list at all", lineNo, err)
		}
		if strings.TrimSpace(name) == "" && canonical == "" {
			warnings = append(warnings, fmt.Sprintf("line %d has neither a substance name nor a CAS number and was skipped", lineNo))
			continue
		}
		out = append(out, Substance{
			Name:  strings.TrimSpace(name),
			CAS:   canonical,
			Limit: strings.TrimSpace(field(row, columns, "limit_as_printed")),
			Note:  strings.TrimSpace(field(row, columns, "note")),
		})
	}
	if len(out) == 0 {
		return nil, warnings, fmt.Errorf("no substances were found in this file: the header was read but every line after it was empty")
	}
	return out, warnings, nil
}

// WriteListCSV writes one loaded list back out, so the operator can check what
// the tool actually holds against the document they transcribed it from.
func WriteListCSV(w io.Writer, list LoadedList) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"list", "version", "issued_by", "list_dated", "loaded_on", "confirmed", "source"}); err != nil {
		return err
	}
	if err := out.Write([]string{list.Name, list.Version, list.Issuer, list.Dated.String(),
		list.LoadedOn.String(), strconv.FormatBool(list.Confirmed), list.Source}); err != nil {
		return err
	}
	if err := out.Write([]string{}); err != nil {
		return err
	}
	if err := out.Write(SubstanceCSVHeader); err != nil {
		return err
	}
	for _, s := range list.Substances {
		if err := out.Write([]string{s.Name, s.CAS, s.Limit, s.Note}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// WriteRegisterCSV writes the append-only chain itself: every row, in order,
// with its hash, what it superseded and why. This is the audit trail, and the
// superseded rows are in it — that is the point of them.
func WriteRegisterCSV(w io.Writer, r *Register) error {
	out := csv.NewWriter(w)
	header := []string{"seq", "kind", "recorded_at_utc", "event_date", "recorded_by",
		"supersedes", "superseded_by", "reason", "subject", "summary", "hash_form", "prev_hash", "hash"}
	if err := out.Write(header); err != nil {
		return err
	}
	superseded := r.Superseded()
	for _, e := range r.Entries {
		by := ""
		if seq, ok := superseded[e.Seq]; ok {
			by = strconv.Itoa(seq)
		}
		supersedes := ""
		if e.Supersedes != 0 {
			supersedes = strconv.Itoa(e.Supersedes)
		}
		if err := out.Write([]string{
			strconv.Itoa(e.Seq), string(e.Kind), e.RecordedAt.UTC().Format("2006-01-02T15:04:05Z"),
			e.EventOn.String(), e.By, supersedes, by, e.Reason,
			entrySubject(e), entrySummary(e), e.HashForm, e.PrevHash, e.Hash,
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func entrySubject(e Entry) string {
	switch e.Kind {
	case KindListLoaded, KindListConfirmed:
		return ListRef{Key: e.Payload.ListKey, Version: e.Payload.ListVersion}.String()
	case KindOrderOpened:
		return e.Payload.OrderRef
	case KindOrderChemical:
		return e.Payload.OrderRef + " / " + e.Payload.ChemicalID
	case KindRetraction:
		return "entry " + strconv.Itoa(e.Supersedes)
	default:
		return e.Payload.ChemicalID
	}
}

func entrySummary(e Entry) string {
	p := e.Payload
	switch e.Kind {
	case KindListLoaded:
		return fmt.Sprintf("%s loaded with %d substances, from: %s", p.ListName, len(p.Substances), p.ListSource)
	case KindListConfirmed:
		return "confirmed against: " + p.ListSource
	case KindChemicalAdded:
		cas := p.CAS
		if cas == "" {
			cas = "no CAS recorded"
		}
		return fmt.Sprintf("%s (%s) from %s", p.TradeName, cas, p.Supplier)
	case KindReportFiled:
		expiry := p.ExpiresOn.String()
		if expiry == "" {
			expiry = "no expiry recorded"
		}
		refs := []string{}
		for _, ref := range p.TestedTo {
			refs = append(refs, ref.String())
		}
		return fmt.Sprintf("report %s from %s vs %s: %s, expires %s", p.ReportNumber, p.Lab, strings.Join(refs, " + "), p.Outcome, expiry)
	case KindDeclaration:
		return fmt.Sprintf("%s claims: %s (a claim, not a test result)", p.ClaimedBy, p.Claim)
	case KindProgrammeStatus:
		return fmt.Sprintf("%s recorded as %s (%s)", p.Programme, p.Level, p.Reference)
	case KindOrderOpened:
		refs := []string{}
		for _, ref := range p.HeldTo {
			refs = append(refs, ref.String())
		}
		return fmt.Sprintf("%s, production %s to %s, held to %s", p.Buyer, p.From, p.To, strings.Join(refs, " + "))
	case KindOrderChemical:
		return "put on the order's bill of chemicals"
	case KindRetraction:
		return "withdrawn"
	}
	return ""
}

func headerIndex(row []string, required []string) (map[string]int, error) {
	columns := map[string]int{}
	for i, name := range row {
		columns[strings.ToLower(strings.TrimSpace(strings.Trim(name, "\ufeff")))] = i
	}
	for _, name := range required {
		if _, ok := columns[name]; !ok {
			return nil, fmt.Errorf("this file has no %q column: the first line has to name the columns, and %s are the ones this tool reads",
				name, strings.Join(SubstanceCSVHeader, ", "))
		}
	}
	return columns, nil
}

func field(row []string, columns map[string]int, name string) string {
	index, ok := columns[name]
	if !ok || index >= len(row) {
		return ""
	}
	return row[index]
}

func blankRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}
