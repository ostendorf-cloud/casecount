// SPDX-License-Identifier: Elastic-2.0
package httpserver

import (
	"github.com/ostendorf-cloud/casecount/internal/api/gen"
	q "github.com/ostendorf-cloud/casecount/internal/db/sqlcgen"
	"testing"
)

func TestRentalNet(t *testing.T) {
	half := &gen.Discount{PercentPermyriad: new(int32(5000)), Reason: "Group"}
	if net(1, half, false) != 1 || net(1, half, true) != 0 {
		t.Fatal("half cent rounding")
	}
	for _, tc := range []struct {
		count, days int32
		rate        int64
		want        string
	}{
		{1000000, 1, 10000000000, "10000000000000000"}, {1000001, 1, 1, ""}, {2147483647, 2147483647, 10000000000, ""}, {2, 2, 100, "400"}, {1, 1, 10000000001, ""},
	} {
		v := gen.Quote{Days: tc.days}
		calculate(&v, []q.RentalLinesRow{{Rentable: true, Quantity: tc.count, DayRateCents: &tc.rate}, {Quantity: 1}})
		if val(v.NetCents) != tc.want || len(v.Lines) != 1 {
			t.Fatal(tc)
		}
	}
}
