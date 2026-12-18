package client

import (
	"context"
	"fmt"
)

type Group struct {
	ID       int64     `json:"id"`
	Name     string    `json:"name"`
	Location string    `json:"location"`
	Active   *Flag     `json:"active"`
	CloudIDs []int64   `json:"cloudIds"`
	Zones    []ZoneRef `json:"zones"`
}

type ZoneRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// normalize populates CloudIDs from the embedded zones array. The MTN Cloud API
// returns a group's clouds under "zones" (e.g. [{id:4}]) rather than a flat
// "cloudIds" list, so this keeps callers using group.CloudIDs working.
func (g *Group) normalize() {
	if len(g.CloudIDs) == 0 {
		for _, zone := range g.Zones {
			g.CloudIDs = append(g.CloudIDs, zone.ID)
		}
	}
}

func (c *Client) GetGroupByName(ctx context.Context, name string) (*Group, error) {
	if name == "" {
		return nil, fmt.Errorf("group name is required")
	}
	rows, err := inventoryPages(c, ctx, "/groups", "groups", func(g *Group) int64 { return g.ID }, map[string]string{"name": name})
	if err != nil {
		return nil, err
	}
	var match *Group
	for i := range rows {
		if rows[i].Name != name {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("ambiguous group %q (IDs %d and %d)", name, match.ID, rows[i].ID)
		}
		match = &rows[i]
	}
	if match == nil {
		return nil, &APIError{StatusCode: 404, Message: fmt.Sprintf("group %q not found", name)}
	}
	match.normalize()
	return match, nil
}

func (c *Client) GetGroup(ctx context.Context, id int64) (*Group, error) {
	var response struct {
		Group Group `json:"group"`
	}
	if err := c.get(ctx, fmt.Sprintf("/groups/%d", id), nil, &response); err != nil {
		return nil, err
	}
	response.Group.normalize()
	return &response.Group, nil
}
