package chem

import (
	"fmt"
	"sort"
	"strings"
)

// This file is the line the whole tool exists to hold: NOT ON THE LOADED LIST
// IS NOT COMPLIANT.
//
// A restricted substance list is a list of what is banned or limited. Finding
// nothing when you look a chemical up tells you one thing only — that this
// particular list does not name it. It does not tell you the drum in the
// storeroom is free of what the list restricts, because what a dye contains is
// a question about the formulation, and only a laboratory report against a
// named version of that list answers it.
//
// So clearance in this tool comes from exactly one place: a current report,
// naming the list and the version it was tested against. Absence from a list
// produces no clearance of any kind, ever. With no list loaded at all, nothing
// here is marked safe: every chemical reads "unassessed" and the headline says
// no list is loaded — never "no banned chemicals found".

// Status is where a chemical stands. Four values, because a bare pass/fail
// would have to fold two very different unknowns into one of them.
type Status string

const (
	// StatusRestricted — the substance itself is named on a loaded list, or a
	// report against that list came back failed. Do not put it in the order.
	StatusRestricted Status = "restricted"
	// StatusUnassessed — nothing is known either way. No list loaded, or no
	// report naming the list in question has ever been filed. This is NOT a
	// pass and it is never folded into a clean count.
	StatusUnassessed Status = "unassessed"
	// StatusExpired — something is known and it does not hold now: the report
	// has lapsed, has no expiry recorded, was issued against a different
	// version, or lapses before the order finishes.
	StatusExpired Status = "expired"
	// StatusCleared — a current report, against a named list version, says
	// this chemical passed. The only state in this tool that means cleared,
	// and it always names what it was cleared against.
	StatusCleared Status = "cleared"
)

// Severity orders the board worst first. Unassessed sits high on purpose: a
// chemical nobody has checked is not a minor administrative gap, and putting
// it below the expired ones is how it ends up unread at the bottom of a page.
func (s Status) Severity() int {
	switch s {
	case StatusRestricted:
		return 0
	case StatusUnassessed:
		return 1
	case StatusExpired:
		return 2
	default:
		return 3
	}
}

// Label is the words the interface and the pack use. They are deliberately not
// one word each: "cleared" on its own invites being read as "compliant".
func (s Status) Label() string {
	switch s {
	case StatusRestricted:
		return "Restricted — do not use"
	case StatusUnassessed:
		return "Unassessed — not checked against anything"
	case StatusExpired:
		return "Report expired, missing or against another version"
	case StatusCleared:
		return "Cleared against a named list version"
	}
	return string(s)
}

// Window is a production window. The zero window means the question is being
// asked about the register in general rather than about one order.
type Window struct {
	From Date `json:"from"`
	To   Date `json:"to"`
}

// Zero reports whether any window was given at all.
func (w Window) Zero() bool { return w.From.Zero() && w.To.Zero() }

// ExpiryState is what a report's expiry date says on the day asked about.
type ExpiryState string

const (
	ExpiryNotRecorded ExpiryState = "no-expiry-recorded"
	ExpiryExpired     ExpiryState = "expired"
	ExpiryInWindow    ExpiryState = "expires-inside-the-production-window"
	ExpiryCurrent     ExpiryState = "current"
)

// ExpiryVerdict is the whole answer about one expiry date.
type ExpiryVerdict struct {
	State       ExpiryState `json:"state"`
	Note        string      `json:"note"`
	DaysLeft    int         `json:"daysLeft,omitempty"`
	DaysElapsed int         `json:"daysElapsed,omitempty"`
}

// AssessExpiry reads one report's expiry date on one day, optionally against
// the production window of an order.
//
// Three things it will not do, each of which has shipped as a bug in some
// register somewhere:
//
//   - It never calls a missing expiry date valid. "No expiry recorded" is its
//     own answer and it is not a pass.
//   - It never reports an expired report as "0 days left". An expired report
//     is reported as expired, with the days that have gone by since.
//   - It never calls a report current for an order when it lapses before the
//     goods finish production. The order is dyed over a window, not on one day.
func AssessExpiry(expires, asOf Date, window Window) ExpiryVerdict {
	if expires.Zero() {
		return ExpiryVerdict{
			State: ExpiryNotRecorded,
			Note:  "no expiry recorded on this report — this is not the same as valid; find the report and record the date it runs to",
		}
	}
	if expires.Before(asOf) {
		elapsed := DaysBetween(expires, asOf)
		return ExpiryVerdict{
			State:       ExpiryExpired,
			DaysElapsed: elapsed,
			Note:        fmt.Sprintf("expired on %s, %s ago", expires, plural(elapsed, "day", "days")),
		}
	}
	left := DaysBetween(asOf, expires)
	if !window.Zero() && !window.To.Zero() && expires.Before(window.To) {
		if !window.From.Zero() && expires.Before(window.From) {
			return ExpiryVerdict{
				State:    ExpiryInWindow,
				DaysLeft: left,
				Note: fmt.Sprintf("runs out on %s, before production on this order even starts on %s — it does not cover this order at all",
					expires, window.From),
			}
		}
		return ExpiryVerdict{
			State:    ExpiryInWindow,
			DaysLeft: left,
			Note: fmt.Sprintf("runs out on %s, which is inside the production window ending %s — it does not cover the whole of this order",
				expires, window.To),
		}
	}
	if left == 0 {
		return ExpiryVerdict{
			State:    ExpiryCurrent,
			DaysLeft: 0,
			Note:     fmt.Sprintf("valid through the whole of today, %s — it is the last day", expires),
		}
	}
	return ExpiryVerdict{
		State:    ExpiryCurrent,
		DaysLeft: left,
		Note:     fmt.Sprintf("valid to %s, %s left", expires, plural(left, "day", "days")),
	}
}

func plural(n int, one, many string) string {
	if n == 1 || n == -1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Requirement is one list, at one version, that the factory is being held to —
// paired with the factory's own loaded copy of it, when there is one. A
// requirement with no loaded copy is the most important row on any board: it
// means nothing at all has been checked against that list.
type Requirement struct {
	Ref    ListRef     `json:"ref"`
	Loaded *LoadedList `json:"loaded"`
	Source string      `json:"source"` // where the requirement came from, in words
}

// Outcome is the reason behind one finding, for the interface to colour by.
type Outcome string

const (
	OutcomeListNotLoaded   Outcome = "list-not-loaded"
	OutcomeNamedOnList     Outcome = "named-on-the-list"
	OutcomePossibleMatch   Outcome = "possible-identity-match"
	OutcomeReportFailed    Outcome = "report-failed"
	OutcomeNoReport        Outcome = "no-report-against-this-list"
	OutcomeVersionMismatch Outcome = "report-against-another-version"
	OutcomeNoExpiry        Outcome = "no-expiry-recorded"
	OutcomeExpired         Outcome = "report-expired"
	OutcomeExpiresInWindow Outcome = "report-lapses-inside-the-window"
	OutcomeCurrent         Outcome = "current-report"
)

// Finding is one chemical measured against one required list version. Every
// field an auditor asks about is on it: the substance, the list and version,
// whether that copy of the list has been confirmed, the report, and its expiry.
type Finding struct {
	Ref           ListRef       `json:"ref"`
	ListName      string        `json:"listName"`
	ListLoaded    bool          `json:"listLoaded"`
	ListConfirmed bool          `json:"listConfirmed"`
	ListLoadedOn  Date          `json:"listLoadedOn"`
	ListDated     Date          `json:"listDated"`
	Outcome       Outcome       `json:"outcome"`
	Status        Status        `json:"status"`
	Detail        string        `json:"detail"`
	ReportNumber  string        `json:"reportNumber"`
	ReportLab     string        `json:"reportLab"`
	ReportIssued  Date          `json:"reportIssued"`
	ReportExpires Date          `json:"reportExpires"`
	Expiry        ExpiryVerdict `json:"expiry"`
}

// Assessment is where one chemical stands against everything it is held to.
type Assessment struct {
	ChemicalID   string    `json:"chemicalId"`
	TradeName    string    `json:"tradeName"`
	ChemicalName string    `json:"chemicalName"`
	CAS          string    `json:"cas"`
	Supplier     string    `json:"supplier"`
	Form         string    `json:"form"`
	Location     string    `json:"location"`
	Status       Status    `json:"status"`
	Headline     string    `json:"headline"`
	Findings     []Finding `json:"findings"`
	Notes        []string  `json:"notes"`
}

// Assess measures one chemical against the requirements given, on one day,
// optionally inside a production window.
func Assess(c Chemical, reqs []Requirement, asOf Date, window Window) Assessment {
	out := Assessment{
		ChemicalID: c.ID, TradeName: c.TradeName, ChemicalName: c.ChemicalName,
		CAS: c.CAS, Supplier: c.Supplier, Form: c.Form, Location: c.Location,
		Findings: []Finding{}, Notes: []string{}, Status: StatusUnassessed,
	}

	if c.CAS == "" {
		out.Notes = append(out.Notes, "No CAS number is recorded for this chemical, so it cannot be matched against any list by identity. Whatever it is cleared for rests entirely on its reports. A dye is often a mixture with no CAS number of its own — in that case record the CAS numbers of the components you were given, as separate entries or in the notes on the report.")
	}
	for _, d := range c.Declarations {
		out.Notes = append(out.Notes, fmt.Sprintf("%s declares: %q (%s). A supplier's declaration is a claim, not a test result, and this tool never treats one as clearance.", d.ClaimedBy, d.Claim, d.On))
	}
	for _, p := range c.Programmes {
		note := fmt.Sprintf("%s status recorded as %q", p.Programme, p.Level)
		if p.Reference != "" {
			note += " (" + p.Reference + ")"
		}
		if !p.ExpiresOn.Zero() {
			note += ", recorded expiry " + p.ExpiresOn.String()
		}
		out.Notes = append(out.Notes, note+". Transcribed by you from that programme's own paper; this tool holds no copy of that programme's criteria and verifies nothing.")
	}

	if len(reqs) == 0 {
		out.Headline = "No restricted substance list has been loaded, so this chemical has not been checked against anything."
		return out
	}

	worst := StatusCleared
	for _, req := range reqs {
		f := assessAgainst(c, req, asOf, window)
		out.Findings = append(out.Findings, f)
		if f.Status.Severity() < worst.Severity() {
			worst = f.Status
		}
	}
	out.Status = worst
	out.Headline = headlineFor(c, out.Findings, worst)
	return out
}

func assessAgainst(c Chemical, req Requirement, asOf Date, window Window) Finding {
	f := Finding{Ref: req.Ref}
	if req.Loaded == nil {
		f.Outcome = OutcomeListNotLoaded
		f.Status = StatusUnassessed
		f.Detail = fmt.Sprintf("%s has not been loaded into this tool, so nothing has been checked against it. Load your own copy of that version before anybody relies on this row.", req.Ref)
		return f
	}

	list := *req.Loaded
	f.ListName = list.Name
	f.ListLoaded = true
	f.ListConfirmed = list.Confirmed
	f.ListLoadedOn = list.LoadedOn
	f.ListDated = list.Dated

	// Identity first. If the substance in the drum is itself named on the
	// list, no report clears it: it is the banned thing.
	if named, how := namedOn(c, list); named {
		if how == OutcomePossibleMatch {
			f.Outcome = OutcomePossibleMatch
			f.Status = StatusRestricted
			f.Detail = fmt.Sprintf("the name recorded for this chemical matches a line on %s (%s), but the CAS numbers do not confirm it. Treated as restricted until somebody checks: a flag that turns out to be wrong costs an e-mail, and a flag that was never raised costs a shipment.", list.Name, list.Version)
			return f
		}
		f.Outcome = OutcomeNamedOnList
		f.Status = StatusRestricted
		f.Detail = fmt.Sprintf("CAS %s is named on your loaded copy of %s (%s, loaded %s). This substance is restricted by that list — a test report does not clear it.", c.CAS, list.Name, list.Version, list.LoadedOn)
		return f
	}

	report, found := newestReportFor(c, req.Ref.Key)
	if !found {
		f.Outcome = OutcomeNoReport
		f.Status = StatusUnassessed
		f.Detail = fmt.Sprintf("no report naming %s has been filed for this chemical. It is not on that list by name or CAS — which says only that the list does not name it, and nothing at all about what is in the drum. Unassessed, not clear.", list.Name)
		return f
	}

	f.ReportNumber = report.Number
	f.ReportLab = report.Lab
	f.ReportIssued = report.IssuedOn
	f.ReportExpires = report.ExpiresOn

	version := reportVersionFor(report, req.Ref.Key)
	if report.Outcome == "fail" {
		f.Outcome = OutcomeReportFailed
		f.Status = StatusRestricted
		f.Detail = fmt.Sprintf("report %s from %s, against %s %s, came back FAILED. This chemical does not meet that list.", report.Number, report.Lab, list.Name, version)
		return f
	}
	if version != req.Ref.Version {
		f.Outcome = OutcomeVersionMismatch
		f.Status = StatusExpired
		f.Detail = fmt.Sprintf("report %s from %s was tested against %s %s, but the version in question is %s. A restricted substance list is revised: a pass against an earlier version is not a pass against this one.", report.Number, report.Lab, list.Name, version, req.Ref.Version)
		return f
	}

	f.Expiry = AssessExpiry(report.ExpiresOn, asOf, window)
	switch f.Expiry.State {
	case ExpiryNotRecorded:
		f.Outcome = OutcomeNoExpiry
		f.Status = StatusExpired
		f.Detail = fmt.Sprintf("report %s from %s, against %s %s, has %s", report.Number, report.Lab, list.Name, version, f.Expiry.Note)
	case ExpiryExpired:
		f.Outcome = OutcomeExpired
		f.Status = StatusExpired
		f.Detail = fmt.Sprintf("report %s from %s, against %s %s, %s", report.Number, report.Lab, list.Name, version, f.Expiry.Note)
	case ExpiryInWindow:
		f.Outcome = OutcomeExpiresInWindow
		f.Status = StatusExpired
		f.Detail = fmt.Sprintf("report %s from %s, against %s %s, %s", report.Number, report.Lab, list.Name, version, f.Expiry.Note)
	default:
		f.Outcome = OutcomeCurrent
		f.Status = StatusCleared
		f.Detail = fmt.Sprintf("cleared against %s %s by report %s from %s, issued %s, %s", list.Name, version, report.Number, report.Lab, report.IssuedOn, f.Expiry.Note)
	}
	if !list.Confirmed {
		f.Detail += fmt.Sprintf(" — but your copy of %s %s has not been confirmed against the published document, so this verdict is unverified.", list.Name, list.Version)
	}
	return f
}

// namedOn looks the chemical up on one loaded list. A CAS match is definite. A
// name match without a CAS match is reported as possible and still treated as
// restricted, because the two mistakes are not the same size.
func namedOn(c Chemical, list LoadedList) (bool, Outcome) {
	possible := false
	for _, s := range list.Substances {
		if c.CAS != "" && s.CAS != "" && c.CAS == s.CAS {
			return true, OutcomeNamedOnList
		}
		if s.Name == "" {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(s.Name))
		if name == strings.ToLower(strings.TrimSpace(c.ChemicalName)) && c.ChemicalName != "" {
			possible = true
		}
		if name == strings.ToLower(strings.TrimSpace(c.TradeName)) && c.TradeName != "" {
			possible = true
		}
	}
	if possible {
		return true, OutcomePossibleMatch
	}
	return false, ""
}

// newestReportFor is the most recently filed report naming this list key. Later
// entries supersede earlier ones in the sense that matters — a renewal — but no
// entry is ever removed, so the older report stays in the register.
func newestReportFor(c Chemical, key string) (Report, bool) {
	var best Report
	found := false
	for _, r := range c.Reports {
		for _, ref := range r.TestedTo {
			if ref.Key != key {
				continue
			}
			if !found || r.Seq > best.Seq {
				best = r
				found = true
			}
		}
	}
	return best, found
}

func reportVersionFor(r Report, key string) string {
	for _, ref := range r.TestedTo {
		if ref.Key == key {
			return ref.Version
		}
	}
	return ""
}

func headlineFor(c Chemical, findings []Finding, worst Status) string {
	name := c.TradeName
	if c.CAS != "" {
		name += " (CAS " + c.CAS + ")"
	}
	for _, f := range findings {
		if f.Status == worst {
			return name + ": " + f.Detail
		}
	}
	return name + ": " + worst.Label()
}

// Counts is the board's summary. There is no single "clean" number here on
// purpose — unassessed has its own column and is never added to cleared.
type Counts struct {
	Total      int `json:"total"`
	Restricted int `json:"restricted"`
	Unassessed int `json:"unassessed"`
	Expired    int `json:"expired"`
	Cleared    int `json:"cleared"`
}

// Board is the whole answer for a set of chemicals against a set of
// requirements.
type Board struct {
	AsOf         Date          `json:"asOf"`
	Window       Window        `json:"window"`
	Requirements []Requirement `json:"requirements"`
	Rows         []Assessment  `json:"rows"`
	Counts       Counts        `json:"counts"`
	Headline     string        `json:"headline"`
	Complete     bool          `json:"complete"`
	Blockers     []string      `json:"blockers"`
}

// AssessAll runs the board, worst first.
func AssessAll(chemicals []Chemical, reqs []Requirement, asOf Date, window Window) Board {
	board := Board{AsOf: asOf, Window: window, Requirements: reqs, Rows: []Assessment{}, Blockers: []string{}}
	for _, c := range chemicals {
		row := Assess(c, reqs, asOf, window)
		board.Rows = append(board.Rows, row)
		board.Counts.Total++
		switch row.Status {
		case StatusRestricted:
			board.Counts.Restricted++
		case StatusUnassessed:
			board.Counts.Unassessed++
		case StatusExpired:
			board.Counts.Expired++
		case StatusCleared:
			board.Counts.Cleared++
		}
	}
	sort.SliceStable(board.Rows, func(i, j int) bool {
		if board.Rows[i].Status.Severity() != board.Rows[j].Status.Severity() {
			return board.Rows[i].Status.Severity() < board.Rows[j].Status.Severity()
		}
		return board.Rows[i].TradeName < board.Rows[j].TradeName
	})

	board.Blockers = blockersFor(board, reqs)
	board.Complete = len(board.Blockers) == 0 && board.Counts.Total > 0
	board.Headline = headlineForBoard(board, reqs)
	return board
}

func blockersFor(board Board, reqs []Requirement) []string {
	blockers := []string{}
	if len(reqs) == 0 {
		blockers = append(blockers, "No restricted substance list has been loaded. Nothing here has been checked against anything.")
	}
	for _, req := range reqs {
		if req.Loaded == nil {
			blockers = append(blockers, fmt.Sprintf("%s is required but has not been loaded into this tool.", req.Ref))
			continue
		}
		if !req.Loaded.Confirmed {
			blockers = append(blockers, fmt.Sprintf("Your copy of %s has not been confirmed against the published document, so every verdict that names it is unverified.", req.Ref))
		}
		if len(req.Loaded.Substances) == 0 {
			blockers = append(blockers, fmt.Sprintf("Your copy of %s was loaded with no substances in it. An empty list matches nothing, which is not the same as nothing being restricted.", req.Ref))
		}
	}
	if board.Counts.Total == 0 {
		blockers = append(blockers, "There are no chemicals on the register.")
	}
	if board.Counts.Restricted > 0 {
		blockers = append(blockers, plural(board.Counts.Restricted, "chemical is", "chemicals are")+" restricted or have failed a report.")
	}
	if board.Counts.Unassessed > 0 {
		blockers = append(blockers, plural(board.Counts.Unassessed, "chemical has", "chemicals have")+" not been checked against a list at all.")
	}
	if board.Counts.Expired > 0 {
		blockers = append(blockers, plural(board.Counts.Expired, "chemical has", "chemicals have")+" no current report against the version in question.")
	}
	return blockers
}

func headlineForBoard(board Board, reqs []Requirement) string {
	if len(reqs) == 0 {
		return "No restricted substance list has been loaded. Nothing in this register has been checked against anything, so treat every chemical on it as unassessed rather than as safe."
	}
	if board.Counts.Total == 0 {
		return "No chemicals are on the register, so there is nothing to check. This is not a clean result."
	}
	if board.Counts.Restricted > 0 {
		return fmt.Sprintf("%s restricted or failed on a loaded list. Do not put these into an order.",
			plural(board.Counts.Restricted, "chemical is", "chemicals are"))
	}
	if board.Counts.Unassessed > 0 || board.Counts.Expired > 0 {
		return fmt.Sprintf("%d of %d chemicals are cleared against a named list version. %d are unassessed and %d have no current report — neither is a pass.",
			board.Counts.Cleared, board.Counts.Total, board.Counts.Unassessed, board.Counts.Expired)
	}
	unverified := 0
	for _, req := range reqs {
		if req.Loaded != nil && !req.Loaded.Confirmed {
			unverified++
		}
	}
	if unverified > 0 {
		return fmt.Sprintf("All %d chemicals have a current report, but %s not been confirmed against the published document, so this is unverified.",
			board.Counts.Total, plural(unverified, "loaded list has", "loaded lists have"))
	}
	return fmt.Sprintf("All %d chemicals carry a current report against every list version checked here, as of %s.", board.Counts.Total, board.AsOf)
}

// CurrentRequirements is every list key the factory has loaded, at its most
// recently loaded version. It is what the register board is measured against
// when no particular order is in question.
func (r *Register) CurrentRequirements() []Requirement {
	newest := map[string]LoadedList{}
	for _, l := range r.Lists() {
		if existing, ok := newest[l.Key]; !ok || l.Seq > existing.Seq {
			newest[l.Key] = l
		}
	}
	out := make([]Requirement, 0, len(newest))
	for _, l := range newest {
		loaded := l
		out = append(out, Requirement{Ref: l.Ref(), Loaded: &loaded,
			Source: "the most recently loaded version of this list in your own register"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ref.Key < out[j].Ref.Key })
	return out
}

// RequirementsFor resolves the list versions a buyer named against what has
// actually been loaded. A version the buyer named and the factory has not
// loaded comes back with a nil list, which is the loudest row on the board.
func (r *Register) RequirementsFor(refs []ListRef, source string) []Requirement {
	out := make([]Requirement, 0, len(refs))
	for _, ref := range refs {
		req := Requirement{Ref: ref, Source: source}
		if loaded, ok := r.List(ref); ok {
			copyOf := loaded
			req.Loaded = &copyOf
		}
		out = append(out, req)
	}
	return out
}

// Board assesses the whole register against the versions it has loaded.
func (r *Register) Board(asOf Date) Board {
	return AssessAll(r.Chemicals(), r.CurrentRequirements(), asOf, Window{})
}
