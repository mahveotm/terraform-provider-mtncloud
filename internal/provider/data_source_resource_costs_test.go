package provider

import (
	"testing"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

func TestResourceCostsProjectAttribution(t *testing.T) {
	rows := []client.Invoice{
		{ID: 1, RefType: "Instance", RefID: 7, Period: "202612", SummaryInvoice: true, ProjectID: 9},
		{ID: 2, RefType: "ComputeServer", RefID: 7, Period: "202612", ProjectID: 9},
		{ID: 3, RefType: "Instance", RefID: 7, Period: "202612", SummaryInvoice: true},
		{ID: 4, RefType: "Instance", RefID: 8, Period: "202612", SummaryInvoice: true},
	}
	got, missing, err := resourceCosts(rows, "202612", "Instance", 7, 9)
	if err != nil || len(got) != 1 || got[0].ID != 1 || !got[0].RunningPrice.IsNull() || missing != 1 {
		t.Fatalf("expected only invoice 1 and one missing project, got %v, %d, %v", got, missing, err)
	}
}
