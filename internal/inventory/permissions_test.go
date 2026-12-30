// SPDX-License-Identifier: Elastic-2.0
package inventory_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	"github.com/ostendorf-cloud/casecount/internal/inventory"
)

func TestJobPermissions(t *testing.T) {
	t.Parallel()
	a, b := uuid.UUID{1}, uuid.UUID{2}
	plan := func(n int32, packed bool, picks ...uuid.UUID) gen.Plan {
		return gen.Plan{Name: "Festival", State: "confirmed", Lines: []gen.PackingLine{{ProductId: a, Quantity: n, Packed: &packed, Picks: picks}}}
	}
	picked := plan(2, false, a)
	packed := plan(2, true, a)
	empty := gen.Plan{Name: "Festival", State: "confirmed"}
	renamed := picked
	renamed.Name = "Show"
	for _, tc := range []struct {
		name                      string
		before, after             gen.Plan
		office, warehouse, review bool
	}{
		{"create", gen.Plan{}, plan(2, false), true, false, true},
		{"create packed", gen.Plan{}, packed, false, false, true},
		{"rename", picked, renamed, true, false, false},
		{"replace pick", picked, plan(2, false, b), false, true, true},
		{"pack", picked, packed, false, true, false},
		{"clear", packed, picked, false, true, false},
		{"shrink to picks", picked, plan(1, false, a), true, false, true},
		{"increase packed", packed, plan(3, true, a), false, false, true},
		{"remove picked", picked, empty, false, false, true},
		{"remove packed", plan(2, true), empty, false, false, true},
		{"remove cleared", plan(2, false), empty, true, false, true},
		{"replace product", picked, gen.Plan{Name: "Festival", State: "confirmed", Lines: []gen.PackingLine{{ProductId: b, Quantity: 2, Packed: new(false)}}}, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := inventory.ComparePlans(tc.before, tc.after)
			for role, want := range map[string]bool{"office": tc.office, "warehouse": tc.warehouse, "owner": true, "read_only": false, "": false} {
				if c.Allowed(role) != want {
					t.Errorf("%q allowed, want %t, changes %+v", role, want, c)
				}
			}
			if c.NeedsReview() != tc.review {
				t.Errorf("want review %t, changes %+v", tc.review, c)
			}
		})
	}
}
