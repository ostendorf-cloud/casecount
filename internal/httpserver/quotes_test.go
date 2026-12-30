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

func TestQuoteLimits(t *testing.T) {
	for _, d := range []gen.Discount{
		{Reason: "Group"}, {Reason: " ", AmountCents: new(int64(1))}, {Reason: "Group", AmountCents: new(int64(1)), PercentPermyriad: new(int32(1))},
		{Reason: "Group", AmountCents: new(int64(10000000001))}, {Reason: "Group", PercentPermyriad: new(int32(10001))},
	} {
		if validDiscount(&d) {
			t.Error("invalid discount accepted")
		}
	}
	for _, lines := range [][]q.RentalLinesRow{nil, {{Rentable: true, DayRateCents: new(int64(99)), Quantity: 1}}} {
		v := gen.Quote{Days: 1, Settings: gen.QuoteSettings{Discount: &gen.Discount{Reason: "Voucher", AmountCents: new(int64(100))}}}
		calculate(&v, lines)
		if v.NetCents != nil {
			t.Error("invalid total")
		}
	}
}
