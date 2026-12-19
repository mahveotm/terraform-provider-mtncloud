package client

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Only decode discovery metadata. The full payload can include workflow
// configuration, default credentials and execution output.
type CatalogItem struct {
	ID                                               int64
	Code, Name, Type, Context, Description, FormType string
	Enabled, Featured, AllowQuantity                 *Flag
}

type CatalogField struct {
	ID, DisplayOrder                                           int64
	FieldName, FieldLabel, Type                                string
	Required, IsHidden, IsLocked, NoBlank                      *Flag
	RequireOnCode, VisibleOnCode, DependsOnCode, VerifyPattern string
	MinVal, MaxVal                                             *int64
}

// Order defaults are private to the form reader and never mapped into Terraform state.
type orderField struct {
	CatalogField
	DefaultValue json.RawMessage
}

type CatalogOrder struct {
	ID                      int64
	Name, Status, OrderDate string
	Quantity                *int64
	Type                    ObjectRef
	Execution               *struct {
		ID     *int64
		Status string
	}
}

func (c *Client) ListCatalogItems(ctx context.Context) ([]CatalogItem, error) {
	list := func(path string) ([]CatalogItem, error) {
		return listInventory(c, ctx, path, "catalogItemTypes", func(r *CatalogItem) int64 { return r.ID })
	}
	rows, err := list("/catalog-item-types")
	if optionalReadUnavailable(err) {
		// The customer view does not expose codes or enabled flags.
		rows, err = list("/catalog/types")
	}
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Name == "" {
			return nil, fmt.Errorf("missing catalog name for item %d", r.ID)
		}
	}
	slices.SortFunc(rows, func(a, b CatalogItem) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return rows, nil
}

// CatalogItemBy resolves exactly one selector. A customer-only listing
// cannot safely translate a code to a product by guessing its current name.
func (c *Client) CatalogItemBy(ctx context.Context, id int64, code, name string) (*CatalogItem, error) {
	if id < 0 || (id == 0 && code == "" && name == "") || (id > 0 && (code != "" || name != "")) || (code != "" && name != "") {
		return nil, fmt.Errorf("specify exactly one positive catalog item ID, code or exact name")
	}
	rows, err := c.ListCatalogItems(ctx)
	if err != nil {
		return nil, err
	}
	return findCatalogItem(rows, id, code, name)
}

// CatalogOrderProduct resolves the expected product for import. A restricted
// customer catalog may omit every code. Only in that case accept a unique
// known name, including historical names. The caller must still match the
// receipt's product ID. Never use this fallback to authorize an order.
func (c *Client) CatalogOrderProduct(ctx context.Context, code string) (*CatalogItem, error) {
	rows, err := c.ListCatalogItems(ctx)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(rows, func(r CatalogItem) bool { return r.Code != "" }) {
		return findCatalogItem(rows, 0, code, "")
	}
	var names []string
	switch code {
	case ContainerEngineCode:
		names = []string{"MTN Container Engine"}
	case KubernetesCode:
		names = []string{"MTN Container Cluster (Self-Managed)"}
	case RabbitMQCode:
		names = []string{"MTN Relay for RabbitMQ"}
	case KafkaCode:
		names = []string{"MTN Streamline for Apache Kafka"}
	case ManagedDBCode:
		names = []string{"MTN Database Service"}
	case MongoCode:
		names = []string{"MTN MongoDB Server"}
	case "Valkey01":
		names = []string{"MTN Boost Cache"}
	case "MySQLINST01":
		names = []string{"MTN MySQL Server", "MTN SQL Database - MySQL", "MTN MySQL"}
	case "PoSQLINST01":
		names = []string{"MTN PostgreSQL Server", "MTN SQL Database · PostgreSQL", "MTN SQL Database - PostgreSQL", "MTN PostgreSQL"}
	case "MariaDB2378":
		names = []string{"MTN MariaDB Server", "MTN SQL Database - MariaDB", "MTN MariaDB"}
	}
	var match *CatalogItem
	for i, row := range rows {
		if slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(row.Name, n) }) {
			if match != nil {
				return nil, fmt.Errorf("ambiguous catalog names for product %q", code)
			}
			match = &rows[i]
		}
	}
	if match == nil || match.ID <= 0 {
		return nil, fmt.Errorf("cannot confirm product %q in the customer catalog", code)
	}
	return match, nil
}

func findCatalogItem(rows []CatalogItem, id int64, code, name string) (*CatalogItem, error) {
	var match *CatalogItem
	hasCodes := false
	for i, r := range rows {
		hasCodes = hasCodes || r.Code != ""
		if r.ID == id || (code != "" && r.Code == code) || (name != "" && r.Name == name) {
			if match != nil {
				return nil, fmt.Errorf("ambiguous catalog item, use its numeric ID")
			}
			match = &rows[i]
		}
	}
	if match == nil {
		if code != "" && !hasCodes {
			return nil, fmt.Errorf("catalog codes are unavailable for this login, use an ID or exact name")
		}
		return nil, fmt.Errorf("no matching product in the visible catalog")
	}
	return match, nil
}

func (c *Client) CatalogFields(ctx context.Context, id int64) ([]CatalogField, error) {
	form, err := c.readCatalogForm(ctx, id)
	if err != nil {
		return nil, err
	}
	fields := make([]CatalogField, len(form))
	for i, f := range form {
		fields[i] = f.CatalogField
	}
	return fields, nil
}

func (c *Client) readCatalogForm(ctx context.Context, id int64) ([]orderField, error) {
	type group struct{ Options []orderField }
	type detail struct {
		ID          int64
		OptionTypes []orderField
		Form        struct {
			Options     []orderField
			FieldGroups []group
		}
	}
	item, err := getByID[detail](c, ctx, fmt.Sprintf("/catalog/types/%d", id), "catalogItemType")
	if err != nil {
		return nil, err
	}
	if id <= 0 || item.ID != id {
		return nil, fmt.Errorf("catalog form did not match item %d", id)
	}
	fields := append(item.OptionTypes, item.Form.Options...)
	for _, g := range item.Form.FieldGroups {
		fields = append(fields, g.Options...)
	}
	fields = slices.DeleteFunc(fields, func(f orderField) bool { return f.FieldName == "" })
	slices.SortStableFunc(fields, func(a, b orderField) int {
		return cmp.Or(cmp.Compare(a.DisplayOrder, b.DisplayOrder), cmp.Compare(a.FieldName, b.FieldName))
	})
	return fields, nil
}

func (c *Client) ListCatalogOrders(ctx context.Context) ([]CatalogOrder, error) {
	rows, err := listInventory(c, ctx, "/catalog/items", "items", func(r *CatalogOrder) int64 { return r.ID })
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b CatalogOrder) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return rows, nil
}

func (c *Client) GetCatalogOrder(ctx context.Context, id int64) (*CatalogOrder, error) {
	order, err := getByID[CatalogOrder](c, ctx, fmt.Sprintf("/catalog/items/%d", id), "item")
	if err != nil {
		return nil, err
	}
	if id <= 0 || order.ID != id {
		return nil, fmt.Errorf("catalog inventory response did not match order item %d", id)
	}
	return order, nil
}
