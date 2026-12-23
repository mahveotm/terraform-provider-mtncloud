package provider

import (
	"math/big"
	"testing"
	"time"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func TestSpendingLimitBoundary(t *testing.T) {
	now := time.Date(2026, 12, 22, 16, 0, 0, 0, time.UTC)
	limit := spendingLimit{currency: "NGN", amount: big.NewRat(100, 1)}
	row := client.Invoice{Period: "202612", Currency: "NGN", LastCostDate: now.Format(time.RFC3339), TotalPrice: "99.999999999999999999", Estimate: true}
	if err := limit.check(row, now); err != nil {
		t.Fatal(err)
	}
	row.TotalPrice = "100.00"
	if limit.check(row, now) == nil {
		t.Fatal("equality must block provisioning")
	}
	row.TotalPrice = "1"
	if limit.check(row, now.Add(24*time.Hour+time.Second)) == nil {
		t.Fatal("stale evidence must block provisioning")
	}
}
