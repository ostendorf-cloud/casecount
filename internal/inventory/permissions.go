// SPDX-License-Identifier: Elastic-2.0
package inventory

import (
	"slices"

	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
)

type JobChanges struct {
	details, reservations, picks, packing bool
}

func (c JobChanges) NeedsReview() bool { return c.reservations || c.picks }

func (c JobChanges) Allowed(role string) bool {
	switch role {
	case "owner":
		return true
	case "warehouse":
		return !c.details && !c.reservations
	case "office":
		return !c.packing && !c.picks
	default:
		return false
	}
}

func optional[T comparable](v *T) (out T) {
	if v != nil {
		return *v
	}
	return out
}

// ComparePlans compares validated lines by product. The zero plan represents a new job.
func ComparePlans(before, after gen.Plan) JobChanges {
	changes := JobChanges{
		details:      before.Name != after.Name || optional(before.Place) != optional(after.Place) || optional(before.Note) != optional(after.Note),
		reservations: before.State != after.State || before.FirstDay != after.FirstDay || before.LastDay != after.LastDay,
	}
	old := make(map[uuid.UUID]gen.PackingLine, len(before.Lines))
	for _, line := range before.Lines {
		old[line.ProductId] = line
	}
	for _, line := range after.Lines {
		prior := old[line.ProductId]
		delete(old, line.ProductId)
		if prior.Quantity != line.Quantity {
			changes.reservations = true
			// A packed mark covers exactly the quantity checked by the crew.
			if optional(prior.Packed) {
				changes.packing = true
			}
		}
		if optional(prior.Packed) != optional(line.Packed) {
			changes.packing = true
		}
		if len(prior.Picks) != len(line.Picks) || slices.ContainsFunc(line.Picks, func(id uuid.UUID) bool { return !slices.Contains(prior.Picks, id) }) {
			changes.picks = true
		}
	}
	for _, line := range old {
		changes.reservations = true
		if optional(line.Packed) || len(line.Picks) > 0 {
			changes.packing = true
		}
	}
	return changes
}
