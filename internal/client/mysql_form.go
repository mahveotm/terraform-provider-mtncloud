package client

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// The standalone MySQL VM workflow is distinct from managed database MDBS001.
const MySQLCode = "MySQLINST01"

type MySQLInput struct {
	CatalogVMInput
	DatabaseName, DatabaseUser, DatabasePassword                  string
	AllowedCIDRs                                                  []string
	UserOwnsDatabase, RequireSSL, UseHostSSL, AutoSecurityUpdates bool
	PasswordExpiryDays                                            *int64
}

// The console form can default to all IPv4 hosts. Always send explicit,
// canonical network prefixes in the comma-separated format MTN expects.
func MySQLHosts(cidrs []string) (string, error) {
	if len(cidrs) == 0 {
		return "", fmt.Errorf("supply at least one client network in allowed_cidrs")
	}
	for _, s := range cidrs {
		p, err := netip.ParsePrefix(s)
		if err != nil || !p.Addr().Is4() || p != p.Masked() || p.Bits() == 0 {
			return "", fmt.Errorf("allowed_cidrs must contain IPv4 networks with prefix lengths 1 to 32 and no host bits. Use /32 for one client")
		}
	}
	hosts := slices.Clone(cidrs)
	slices.Sort(hosts)
	return strings.Join(slices.Compact(hosts), ", "), nil
}

func (c *Client) MySQLOrder(ctx context.Context, in MySQLInput) (CatalogOrderRequest, error) {
	hosts, err := MySQLHosts(in.AllowedCIDRs)
	if err != nil {
		return CatalogOrderRequest{}, err
	}
	if (in.DatabaseUser == "") != (strings.TrimSpace(in.DatabasePassword) == "") {
		return CatalogOrderRequest{}, fmt.Errorf("provide a database user and its password together")
	}
	if in.UserOwnsDatabase && (in.DatabaseUser == "" || in.DatabaseName == "") {
		return CatalogOrderRequest{}, fmt.Errorf("user_owns_database requires database_name and database_user")
	}
	if in.PasswordExpiryDays != nil && *in.PasswordExpiryDays < 0 {
		return CatalogOrderRequest{}, fmt.Errorf("password_expiry_days cannot be negative")
	}
	order, err := c.catalogVMOrder(ctx, MySQLCode, "mysqlVersion", in.CatalogVMInput)
	if err != nil {
		return CatalogOrderRequest{}, err
	}
	v := order.Values
	v["hostCIDRs"] = hosts
	v["makeUserDbOwner"] = in.UserOwnsDatabase
	v["requireSSL"] = in.RequireSSL
	v["useHostSSL"] = in.UseHostSSL
	v["autoSecurityUpdates"] = in.AutoSecurityUpdates
	if in.DatabaseName != "" {
		v["dbName"] = in.DatabaseName
	}
	if in.DatabaseUser != "" {
		v["dbUsername"] = in.DatabaseUser
		v["dbPassword"] = catalogPassword(in.DatabasePassword)
	}
	if in.PasswordExpiryDays != nil {
		v["passwordExpiryDays"] = *in.PasswordExpiryDays
	}
	return order, nil
}
