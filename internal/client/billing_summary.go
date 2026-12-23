package client

import (
	"context"
	"fmt"
)

// BillingSummary selects the authenticated tenant's consolidated invoice.
// Other views can include the same charges, so never sum or substitute them.
func (c *Client) BillingSummary(ctx context.Context, period string) (Invoice, error) {
	if !ValidInvoicePeriod(period) {
		return Invoice{}, fmt.Errorf("billing period must be a calendar month in YYYYMM format")
	}
	invoices, err := c.ListInvoices(ctx)
	if err != nil {
		return Invoice{}, err
	}
	return monthlyAccountInvoice(invoices, period)
}

func monthlyAccountInvoice(invoices []Invoice, period string) (Invoice, error) {
	var summary *Invoice
	for i := range invoices {
		row := &invoices[i]
		if row.Period != period || row.RefType != "Account" {
			continue
		}
		if !row.SummaryInvoice || row.Interval != "month" {
			return Invoice{}, fmt.Errorf("expected a monthly account summary invoice for %s", period)
		}
		if summary != nil {
			return Invoice{}, fmt.Errorf("multiple account summary invoices found for %s", period)
		}
		summary = row
	}
	if summary == nil {
		return Invoice{}, fmt.Errorf("no account summary invoice found for %s", period)
	}
	return *summary, nil
}
