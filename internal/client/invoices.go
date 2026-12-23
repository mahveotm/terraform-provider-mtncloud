package client

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"time"
)

// Invoice excludes names, tags and nested resource details from billing state.
// Prices retain the API's decimal precision. An absent running price stays empty.
type Invoice struct {
	ID, AccountID, RefID, ProjectID                               int64
	Period, Interval, RefType, Currency, TotalPrice, RunningPrice string
	Estimate, SummaryInvoice                                      bool
	LastUpdated, LastCostDate                                     string
}

type invoiceResponse struct {
	ID, RefID                           int64
	Account                             struct{ ID int64 }
	Project                             *struct{ ID int64 }
	Period, Interval, RefType, Currency string
	TotalPrice, RunningPrice            json.Number
	Estimate, SummaryInvoice            *bool
	LastUpdated, LastCostDate           string
}

const InvoicePeriodPattern = `^[1-9][0-9]{3}(0[1-9]|1[0-2])$`

var (
	invoicePeriod   = regexp.MustCompile(InvoicePeriodPattern)
	invoiceCurrency = regexp.MustCompile("^[A-Z]{3}$")
	invoiceType     = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]{0,63}$")
	// Bound the significand and exponent before any exact rational conversion.
	invoicePrice = regexp.MustCompile(`^-?(0|[1-9][0-9]{0,37})(\.[0-9]{1,38})?([eE][+-]?[0-9]{1,2})?$`)
)

func ValidInvoicePeriod(period string) bool {
	return invoicePeriod.MatchString(period)
}

func (c *Client) ListInvoices(ctx context.Context) ([]Invoice, error) {
	scoped, err := c.reviewSession(ctx, c.expectedTenantID)
	if err != nil {
		return nil, err
	}
	rows, err := inventoryPages(scoped, ctx, "/invoices", "invoices", func(v *invoiceResponse) int64 { return v.ID }, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot verify the complete invoice inventory; check invoice read permissions and retry")
	}
	invoices := make([]Invoice, 0, len(rows))
	for _, row := range rows {
		if row.Account.ID != scoped.expectedTenantID || row.RefType == "Account" && row.RefID != row.Account.ID {
			return nil, fmt.Errorf("invoice account does not match the authenticated tenant")
		}
		if row.RefID <= 0 || !invoiceType.MatchString(row.RefType) || row.Interval != "month" || !ValidInvoicePeriod(row.Period) ||
			!invoiceCurrency.MatchString(row.Currency) || !invoicePrice.MatchString(row.TotalPrice.String()) ||
			(row.RunningPrice != "" && !invoicePrice.MatchString(row.RunningPrice.String())) ||
			row.Estimate == nil || row.SummaryInvoice == nil {
			return nil, fmt.Errorf("invalid or incomplete monthly invoice")
		}
		if _, err := time.Parse(time.RFC3339, row.LastUpdated); err != nil {
			return nil, fmt.Errorf("invalid invoice update timestamp")
		}
		if row.LastCostDate != "" {
			if _, err := time.Parse(time.RFC3339, row.LastCostDate); err != nil {
				return nil, fmt.Errorf("invalid invoice cost timestamp")
			}
		}
		var projectID int64
		if row.Project != nil {
			if row.Project.ID <= 0 {
				return nil, fmt.Errorf("invalid invoice project")
			}
			projectID = row.Project.ID
		}
		invoices = append(invoices, Invoice{ID: row.ID, AccountID: row.Account.ID, RefID: row.RefID, ProjectID: projectID,
			Period: row.Period, Interval: row.Interval, RefType: row.RefType, Currency: row.Currency,
			TotalPrice: row.TotalPrice.String(), RunningPrice: row.RunningPrice.String(),
			Estimate: *row.Estimate, SummaryInvoice: *row.SummaryInvoice, LastUpdated: row.LastUpdated, LastCostDate: row.LastCostDate})
	}
	slices.SortFunc(invoices, func(a, b Invoice) int { return cmp.Compare(a.ID, b.ID) })
	return invoices, nil
}
