package client

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// DatabaseEngine identifies standalone VM workflows only. The managed
// database service (MDBS001) has a different order and ownership contract.
type DatabaseEngine string

const (
	MySQL      DatabaseEngine = "MySQLINST01"
	PostgreSQL DatabaseEngine = "PoSQLINST01"
	MariaDB    DatabaseEngine = "MariaDB2378"
)

type DatabaseInput struct {
	CatalogVMInput
	DatabaseName, DatabaseUser, DatabasePassword                  string
	AllowedCIDRs                                                  []string
	UserOwnsDatabase, RequireSSL, UseHostSSL, AutoSecurityUpdates bool
	PasswordExpiryDays                                            *int64
}

// The console form can default to all IPv4 hosts. Always send explicit,
// canonical network prefixes in the comma-separated format MTN expects.
func DatabaseHosts(cidrs []string) (string, error) {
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

func (c *Client) DatabaseOrder(ctx context.Context, engine DatabaseEngine, in DatabaseInput) (CatalogOrderRequest, error) {
	hosts, err := DatabaseHosts(in.AllowedCIDRs)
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
	var versionKey string
	switch engine {
	case MySQL:
		versionKey = "mysqlVersion"
	case PostgreSQL:
		versionKey = "pgVersion"
	case MariaDB:
		versionKey = "mariadbVersion"
	default:
		return CatalogOrderRequest{}, fmt.Errorf("unsupported standalone database product")
	}
	order, err := c.catalogVMOrder(ctx, string(engine), versionKey, in.CatalogVMInput)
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
