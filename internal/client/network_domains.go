package client

import (
	"context"
	"fmt"
)

// NetworkDomain is a DNS / Active Directory domain in MTN Cloud.
type NetworkDomain struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	FQDN             string `json:"fqdn"`
	Visibility       string `json:"visibility"`
	Active           *Flag  `json:"active"`
	PublicZone       *Flag  `json:"publicZone"`
	DomainController *Flag  `json:"domainController"`
	DomainUsername   string `json:"domainUsername"`
}

// NetworkDomainInput is the create/update payload.
type NetworkDomainInput struct {
	Name             string
	Description      string
	FQDN             string
	Visibility       string
	Active           *bool
	PublicZone       *bool
	DomainController *bool
	DomainUsername   string
	DomainPassword   string
}

func networkDomainBody(input NetworkDomainInput) map[string]any {
	domain := map[string]any{"name": input.Name}
	if input.Description != "" {
		domain["description"] = input.Description
	}
	if input.FQDN != "" {
		domain["fqdn"] = input.FQDN
	}
	if input.Visibility != "" {
		domain["visibility"] = input.Visibility
	}
	if input.Active != nil {
		domain["active"] = *input.Active
	}
	if input.PublicZone != nil {
		domain["publicZone"] = *input.PublicZone
	}
	if input.DomainController != nil {
		domain["domainController"] = *input.DomainController
	}
	if input.DomainUsername != "" {
		domain["domainUsername"] = input.DomainUsername
	}
	if input.DomainPassword != "" {
		domain["domainPassword"] = input.DomainPassword
	}
	return map[string]any{"networkDomain": domain}
}

func (c *Client) CreateNetworkDomain(ctx context.Context, input NetworkDomainInput) (*NetworkDomain, error) {
	return createObj[NetworkDomain](c, ctx, "/networks/domains", "networkDomain", networkDomainBody(input))
}

func (c *Client) GetNetworkDomain(ctx context.Context, id int64) (*NetworkDomain, error) {
	domain, err := getByID[NetworkDomain](c, ctx, fmt.Sprintf("/networks/domains/%d", id), "networkDomain")
	if !IsNotFound(err) {
		return domain, err
	}

	// MTN can list a shared domain while returning 404 for its detail URL.
	// Confirm absence by ID before Terraform removes it from state.
	domains, listErr := listInventory(c, ctx, "/networks/domains", "networkDomains", func(d *NetworkDomain) int64 { return d.ID })
	if listErr != nil {
		return nil, fmt.Errorf("cannot verify network domain %d in the domain list: %w", id, listErr)
	}
	for i := range domains {
		if domains[i].ID == id {
			return &domains[i], nil
		}
	}
	return nil, err
}

func (c *Client) GetNetworkDomainByName(ctx context.Context, name string) (*NetworkDomain, error) {
	return firstByName[NetworkDomain](c, ctx, "/networks/domains", "networkDomains", name)
}

func (c *Client) UpdateNetworkDomain(ctx context.Context, id int64, input NetworkDomainInput) (*NetworkDomain, error) {
	return updateObj[NetworkDomain](c, ctx, fmt.Sprintf("/networks/domains/%d", id), "networkDomain", networkDomainBody(input))
}

func (c *Client) DeleteNetworkDomain(ctx context.Context, id int64) error {
	return c.delete(ctx, fmt.Sprintf("/networks/domains/%d", id), nil)
}

func (c *Client) ListNetworkDomains(ctx context.Context) ([]NetworkDomain, error) {
	return listObjects[NetworkDomain](c, ctx, "/networks/domains", "networkDomains")
}
