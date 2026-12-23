package client

import "testing"

func TestMonthlyAccountInvoice(t *testing.T) {
	rows := []Invoice{
		{RefType: "ComputeSite", Period: "202612", Interval: "month", SummaryInvoice: true},
		{RefType: "Account", Period: "202611", Interval: "month", SummaryInvoice: true},
	}
	if _, err := monthlyAccountInvoice(rows, "202612"); err == nil {
		t.Fatal("accepted another summary in place of a missing account invoice")
	}
	account := Invoice{ID: 3, RefType: "Account", Period: "202612", Interval: "month", SummaryInvoice: true, TotalPrice: "100.00000000000001", Estimate: true}
	rows = append(rows, account)
	got, err := monthlyAccountInvoice(rows, "202612")
	if err != nil || got.ID != account.ID || got.TotalPrice != account.TotalPrice || !got.Estimate {
		t.Fatalf("wrong account invoice: %+v, %v", got, err)
	}
	account.ID++
	if _, err := monthlyAccountInvoice(append(rows, account), "202612"); err == nil {
		t.Fatal("ambiguous account summary accepted")
	}
}
