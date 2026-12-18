package client

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

type CatalogOption struct{ Name, Value string }
type CatalogScope struct {
	Group, ResourcePool string
	CloudID             int64
	Values              map[string]string
}

func (c *Client) catalogPlacement(ctx context.Context, s CatalogScope) (int64, int64, *ResourcePool, error) {
	if s.Group == "" {
		return 0, 0, nil, fmt.Errorf("set group on the provider or catalog options data source to resolve placement")
	}
	g, err := c.GetGroupByName(ctx, s.Group)
	if err != nil {
		return 0, 0, nil, err
	}
	if g.ID <= 0 || g.Name != s.Group {
		return 0, 0, nil, fmt.Errorf("group lookup did not match the requested group")
	}
	var pool *ResourcePool
	var cloud int64
	for _, id := range g.CloudIDs {
		if id <= 0 || (s.CloudID != 0 && s.CloudID != id) {
			continue
		}
		if s.ResourcePool == "" {
			if cloud != 0 {
				return 0, 0, nil, fmt.Errorf("multiple clouds match, set cloud_id")
			}
			cloud = id
			continue
		}
		pools, err := c.ListResourcePools(ctx, id, g.ID)
		if err != nil {
			return 0, 0, nil, err
		}
		for _, p := range pools {
			if p.Name != s.ResourcePool && p.ProvisioningCode() != NormalizeResourcePoolID(s.ResourcePool) {
				continue
			}
			if pool != nil {
				return 0, 0, nil, fmt.Errorf("ambiguous project, use cloud_id and a unique pool code")
			}
			pool = &p
			cloud = id
		}
	}
	if cloud == 0 {
		return 0, 0, nil, fmt.Errorf("no matching cloud and project in the requested group")
	}
	return g.ID, cloud, pool, nil
}

// CatalogOptions resolves field IDs from the current product. Only allow
// non-secret choice dependencies into the URL, never arbitrary query keys.
func (c *Client) CatalogOptions(ctx context.Context, id int64, field string, s CatalogScope) ([]CatalogOption, error) {
	fields, err := c.CatalogFields(ctx, id)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]CatalogField)
	var groupKey string
	for _, f := range fields {
		if _, exists := byName[f.FieldName]; exists {
			return nil, fmt.Errorf("ambiguous field %q on item %d", f.FieldName, id)
		}
		byName[f.FieldName] = f
		if f.Type == "group" {
			groupKey = f.FieldName
		}
	}
	target, ok := byName[field]
	if !ok || target.ID <= 0 || (target.Type != "select" && target.Type != "radio") {
		return nil, fmt.Errorf("choose a select or radio field from catalog item %d", id)
	}
	q := make(map[string]string)
	for key, v := range s.Values {
		f, found := byName[key]
		if !found || key == field || (f.Type != "select" && f.Type != "radio" && f.Type != "checkbox") || key == "catalogItemTypeId" || key == "optionTypeId" || strings.Contains(key, ".") || v == "" {
			return nil, fmt.Errorf("form_values must contain only other non-empty select, radio or checkbox values from this product")
		}
		q[key] = v
		q["config.customOptions."+key] = v
	}
	if target.DependsOnCode == "resourcepool" && s.ResourcePool == "" {
		return nil, fmt.Errorf("field %q requires resource_pool and group to resolve project options", field)
	}
	if groupKey != "" && (s.Group != "" || s.ResourcePool != "" || s.CloudID != 0) {
		group, cloud, pool, err := c.catalogPlacement(ctx, s)
		if err != nil {
			return nil, err
		}
		q[groupKey] = strconv.FormatInt(group, 10)
		q["cloud"] = strconv.FormatInt(cloud, 10)
		if pool != nil {
			q["resourcepool"] = pool.ProvisioningCode()
			q["config.customOptions.resourcepool"] = pool.ProvisioningCode()
		}
	}
	return c.readCatalogOptions(ctx, id, target, q)
}

func (c *Client) readCatalogOptions(ctx context.Context, id int64, target CatalogField, q map[string]string) ([]CatalogOption, error) {
	field := target.FieldName
	q["catalogItemTypeId"] = strconv.FormatInt(id, 10)
	q["optionTypeId"] = strconv.FormatInt(target.ID, 10)
	var result struct {
		Data []struct {
			Name  string
			Value json.RawMessage
		}
	}
	if err := c.get(ctx, "/options/list", q, &result); err != nil {
		return nil, fmt.Errorf("read choices for item %d field %q: %s", id, field, optionalReadIssue(err))
	}
	if result.Data == nil {
		return nil, fmt.Errorf("missing options data for item %d field %q", id, field)
	}
	options := make([]CatalogOption, 0, len(result.Data))
	for _, r := range result.Data {
		var value any
		dec := json.NewDecoder(strings.NewReader(string(r.Value)))
		dec.UseNumber()
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("missing option value for field %q", field)
		}
		switch value.(type) {
		case string, json.Number, bool:
			options = append(options, CatalogOption{r.Name, fmt.Sprint(value)})
		default:
			return nil, fmt.Errorf("expected a scalar option value for field %q", field)
		}
	}
	return options, nil
}
