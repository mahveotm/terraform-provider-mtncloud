package provider

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/mahveotm/terraform-provider-mtncloud/internal/client"
)

type spendingLimit struct {
	currency string
	amount   *big.Rat
}

var limitAmount = regexp.MustCompile(`^(0|[1-9][0-9]{0,17})(\.[0-9]{1,6})?$`)
var limitCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

func parseSpendingLimit(value types.Object, tenant int64) (*spendingLimit, error) {
	if value.IsNull() {
		return nil, nil
	}
	fields := value.Attributes()
	currency, _ := fields["currency"].(types.String)
	amount, _ := fields["amount"].(types.String)
	if value.IsUnknown() || !limitCurrency.MatchString(currency.ValueString()) || !limitAmount.MatchString(amount.ValueString()) {
		return nil, fmt.Errorf("set monthly_spending_limit with a known three-letter uppercase currency and a nonnegative decimal amount (up to 18 whole and 6 fractional digits)")
	}
	if tenant <= 0 {
		return nil, fmt.Errorf("set expected_tenant_id or a tenant placement policy to bind the spending limit to the account being billed")
	}
	n, _ := new(big.Rat).SetString(amount.ValueString())
	return &spendingLimit{currency.ValueString(), n}, nil
}

// Compare the original decimal, never a rounded display value. Usage can lag
// provisioning. A successful check reserves no capacity for concurrent creates.
func (limit *spendingLimit) check(row client.Invoice, now time.Time) error {
	period := now.UTC().Format("200601")
	if row.Period != period || row.Currency != limit.currency {
		return fmt.Errorf("expected a %s account invoice for %s", limit.currency, period)
	}
	asOf, err := time.Parse(time.RFC3339, row.LastCostDate)
	if err != nil || asOf.UTC().Format("200601") != period || asOf.After(now) || now.Sub(asOf) > 24*time.Hour {
		return fmt.Errorf("cannot verify current-month costs within the last 24 hours")
	}
	total, ok := new(big.Rat).SetString(row.TotalPrice)
	if !ok || total.Sign() < 0 {
		return fmt.Errorf("cannot verify a nonnegative account total")
	}
	if total.Cmp(limit.amount) >= 0 {
		return fmt.Errorf("reported %s charges for %s have reached or exceeded monthly_spending_limit (estimate=%t)", row.Currency, period, row.Estimate)
	}
	return nil
}

// Resources with additional plan logic call checkSpendingPlan themselves.
type provisioningBase struct{ resourceBase }

func (b *provisioningBase) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	b.checkSpendingPlan(ctx, req, resp)
}

func (b *provisioningBase) checkSpendingPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) bool {
	return !req.Plan.Raw.IsNull() && (req.State.Raw.IsNull() || len(resp.RequiresReplace) > 0) && b.spendingBlocked(ctx, &resp.Diagnostics)
}

// Do not cache a planning decision. Each create checks the invoice again,
// including when Terraform applies a saved plan.
func (b *provisioningBase) spendingBlocked(ctx context.Context, d *diag.Diagnostics) bool {
	if b.defaults == nil || b.defaults.spending == nil {
		return false
	}
	row, err := b.client.BillingSummary(ctx, time.Now().UTC().Format("200601"))
	if err == nil {
		err = b.defaults.spending.check(row, time.Now())
	}
	if err != nil {
		d.AddError("Provisioning blocked by monthly spending limit", err.Error())
		return true
	}
	return false
}
