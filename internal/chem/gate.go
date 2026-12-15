package chem

import (
	"fmt"
)

// The gate is the question the storeroom actually asks: this order is for this
// buyer, these drums are going into it, is any of them something that must not
// be there?
//
// It is answered against the list versions the BUYER named, not against
// whatever the factory happens to have loaded — those are different questions
// and the difference is the whole point. A buyer who holds you to version 3 of
// a list is not satisfied by a pass against version 2, and a buyer who holds
// you to a list you have never loaded is not satisfied at all.

// Decision is the gate's answer. There are three, and none of them is the word
// "compliant": this tool records evidence, it does not certify anybody.
type Decision string

const (
	// DecisionBlocked — something on this order must not go in, or cannot be
	// shown to be allowed in.
	DecisionBlocked Decision = "blocked"
	// DecisionEvidenceComplete — every chemical on the order carries a current
	// report against every version the buyer named, and every one of those
	// lists has been confirmed against its published document.
	DecisionEvidenceComplete Decision = "evidence-complete"
	// DecisionUnverified — the evidence is all there, but at least one loaded
	// list has not been confirmed, so the verdicts resting on it are the
	// factory's own transcription and nothing more.
	DecisionUnverified Decision = "evidence-complete-but-unverified"
)

// Gate is the whole answer for one order.
type Gate struct {
	Order     Order    `json:"order"`
	AsOf      Date     `json:"asOf"`
	Board     Board    `json:"board"`
	Decision  Decision `json:"decision"`
	Statement string   `json:"statement"`
	Caveats   []string `json:"caveats"`
}

// Gate assesses every chemical on an order against the versions the buyer
// named, over the order's own production window.
func (r *Register) Gate(orderRef string, asOf Date) (Gate, error) {
	order, ok := r.Order(orderRef)
	if !ok {
		return Gate{}, fmt.Errorf("there is no order %q on the register", orderRef)
	}

	reqs := r.RequirementsFor(order.HeldTo, "named by "+order.Buyer+" on order "+order.Ref)
	chemicals := make([]Chemical, 0, len(order.Chemicals))
	for _, id := range order.Chemicals {
		if c, ok := r.Chemical(id); ok {
			chemicals = append(chemicals, c)
		}
	}

	window := Window{From: order.From, To: order.To}
	board := AssessAll(chemicals, reqs, asOf, window)

	gate := Gate{Order: order, AsOf: asOf, Board: board, Caveats: []string{}}

	if len(order.Chemicals) == 0 {
		gate.Decision = DecisionBlocked
		gate.Statement = fmt.Sprintf("No chemical has been put on order %s yet. An order with nothing on it is not an order that has been checked.", order.Ref)
		return gate, nil
	}

	unverified := 0
	for _, req := range reqs {
		if req.Loaded != nil && !req.Loaded.Confirmed {
			unverified++
		}
	}

	switch {
	case board.Counts.Restricted > 0 || board.Counts.Unassessed > 0 || board.Counts.Expired > 0 || len(reqs) == 0:
		gate.Decision = DecisionBlocked
	case unverified > 0:
		gate.Decision = DecisionUnverified
	default:
		gate.Decision = DecisionEvidenceComplete
	}

	switch gate.Decision {
	case DecisionBlocked:
		gate.Statement = fmt.Sprintf("Order %s for %s is NOT ready: %s", order.Ref, order.Buyer, board.Headline)
	case DecisionUnverified:
		gate.Statement = fmt.Sprintf("Every one of the %d chemicals on order %s carries a current report against the %s %s named, over the production window %s to %s. %s has not been confirmed against the published document, so this rests on your own transcription.",
			board.Counts.Total, order.Ref, plural(len(reqs), "list version", "list versions"), order.Buyer,
			order.From, order.To, plural(unverified, "One loaded list", "More than one loaded list"))
	default:
		gate.Statement = fmt.Sprintf("Every one of the %d chemicals on order %s carries a current report against the %s %s named, over the production window %s to %s.",
			board.Counts.Total, order.Ref, plural(len(reqs), "list version", "list versions"), order.Buyer, order.From, order.To)
	}

	gate.Caveats = append(gate.Caveats,
		"This says what is in your register and nothing else. A drum that was never entered cannot appear here, and a chemical nobody tested cannot be cleared by this tool or by any other.",
		"The laboratory decides whether a result meets a limit, against the list version printed on its report. This tool does not hold anybody's limits and does no concentration arithmetic.",
		"This is not a certificate of compliance and it makes nobody compliant. It is a record of which reports you hold, against which version, and when they run out.")
	if !order.To.Zero() {
		gate.Caveats = append(gate.Caveats, fmt.Sprintf("Reports are measured against the whole production window, which ends %s. A report that lapses inside the window does not cover the order even though it is valid today.", order.To))
	}
	return gate, nil
}

// GateChemical answers the gate for one chemical against one order, which is
// the check to run before the drum is ever taken off the shelf for it. The
// chemical does not have to be on the order yet.
func (r *Register) GateChemical(orderRef, chemicalID string, asOf Date) (Assessment, Order, error) {
	order, ok := r.Order(orderRef)
	if !ok {
		return Assessment{}, Order{}, fmt.Errorf("there is no order %q on the register", orderRef)
	}
	chemical, ok := r.Chemical(chemicalID)
	if !ok {
		return Assessment{}, Order{}, fmt.Errorf("there is no chemical %q on the register", chemicalID)
	}
	reqs := r.RequirementsFor(order.HeldTo, "named by "+order.Buyer+" on order "+order.Ref)
	return Assess(chemical, reqs, asOf, Window{From: order.From, To: order.To}), order, nil
}
