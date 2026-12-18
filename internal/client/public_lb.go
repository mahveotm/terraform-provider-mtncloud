package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

type LBIPPool struct{ Name, ExternalID string }
type PublicIP struct {
	ID      string
	Address string `json:"floating_ip_address"`
	Pool    string `json:"floating_network_id"`
}

func (c *Client) PublicPools(ctx context.Context, network int64) ([]LBIPPool, error) {
	if network <= 0 {
		return nil, fmt.Errorf("invalid network")
	}
	r, err := c.runLB(ctx, "fip-options", map[string]any{"networkId": fmt.Sprint(network)})
	if err != nil {
		return nil, err
	}
	pools := r.Result.FloatingIPPools
	if pools == nil {
		return nil, fmt.Errorf("missing pool inventory")
	}
	seen := map[string]bool{}
	for _, p := range pools {
		if p.ExternalID == "" || seen[p.ExternalID] || p.Name == "" {
			return nil, fmt.Errorf("invalid floating pool inventory")
		}
		seen[p.ExternalID] = true
	}
	return pools, nil
}

func (c *Client) PublicAddress(ctx context.Context, ref LBRef) (string, error) {
	r, err := c.runLB(ctx, "list", map[string]any{"networkId": ref.network()})
	if err != nil {
		return "", err
	}
	l := r.Result
	if !l.CanManage || l.LoadBalancers == nil || l.Total == nil || len(l.LoadBalancers) != *l.Total {
		return "", fmt.Errorf("incomplete load balancer list")
	}
	seen := map[string]bool{}
	var address string
	for _, v := range l.LoadBalancers {
		if v.ID == "" || seen[v.ID] {
			return "", fmt.Errorf("invalid load balancer inventory")
		}
		seen[v.ID] = true
		if v.ID == ref.LoadBalancerID {
			if !v.Known || (v.Floating != "" && net.ParseIP(v.Floating) == nil) {
				return "", fmt.Errorf("public address is not confirmed")
			}
			address = v.Floating
		}
	}
	if !seen[ref.LoadBalancerID] {
		return "", fmt.Errorf("load balancer is not present in the selected network")
	}
	return address, nil
}

// Detach has no address selector. Refuse to release any address except the
// recorded allocation, including when an operator has reassigned the VIP.
func (c *Client) ChangePublicAddress(ctx context.Context, ref LBRef, pool, previous string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	select {
	case c.lbWrites <- struct{}{}:
		defer func() { <-c.lbWrites }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	current, err := c.PublicAddress(ctx, ref)
	if err != nil {
		return "", err
	}
	if previous != "" && current == "" {
		return "", nil
	}
	if current != previous {
		return "", fmt.Errorf("public address changed outside Terraform. Refusing to modify the binding")
	}
	args := map[string]any{"networkId": ref.network(), "lbId": ref.LoadBalancerID}
	action := "fip-detach"
	if previous == "" {
		pools, err := c.PublicPools(ctx, ref.NetworkID)
		if err != nil {
			return "", err
		}
		name := ""
		for _, p := range pools {
			if p.ExternalID == pool {
				name = p.Name
			}
		}
		if name == "" {
			return "", fmt.Errorf("unknown allocation pool")
		}
		routers, err := c.ListRouters(ctx)
		if err != nil {
			return "", fmt.Errorf("cannot verify router")
		}
		linked := false
		for _, router := range routers {
			if router.Interfaces == nil {
				detail, err := c.GetRouter(ctx, router.ID)
				if err != nil {
					return "", fmt.Errorf("cannot verify router interfaces")
				}
				router = *detail
			}
			for _, id := range router.InternalNetworkIDs() {
				if id == ref.NetworkID && router.ExternalNetwork.Name == name {
					linked = true
				}
			}
		}
		if !linked {
			return "", fmt.Errorf("no verified route between network and floating IP pool")
		}
		action = "fip-attach"
		args["floatingIpPoolId"] = pool
	} else {
		args["release"] = true
	}
	reply, err := c.runLB(ctx, action, args)
	if err != nil {
		return "", fmt.Errorf("%w. Inspect the VIP before retrying", err)
	}
	want := ""
	if previous == "" {
		ip := reply.Result.FloatingIP
		if ip == nil || ip.ID == "" || net.ParseIP(ip.Address) == nil || ip.Pool != pool {
			return "", fmt.Errorf("allocation identity unverified. Inspect the VIP before retrying")
		}
		want = ip.Address
	}
	for {
		actual, err := c.PublicAddress(ctx, ref)
		if err != nil {
			return want, err
		}
		if actual == want {
			return want, nil
		}
		if actual != previous {
			return want, fmt.Errorf("unexpected public address. Inspect the VIP")
		}
		select {
		case <-ctx.Done():
			return want, ctx.Err()
		case <-time.After(4 * time.Second):
		}
	}
}

type Certificate struct {
	Fingerprint      string
	ID               int64
	Name, DomainName string
	Type             struct{ Code string }
}

func (c *Client) GetCertificate(ctx context.Context, id int64) (*Certificate, error) {
	cert, err := getByID[Certificate](c, ctx, fmt.Sprintf("/certificates/%d", id), "certificate")
	if err != nil {
		return nil, err
	}
	if cert.ID != id || id <= 0 || cert.Name == "" {
		return nil, fmt.Errorf("certificate identity mismatch")
	}
	return cert, nil
}
func (c *Client) verifiedHTTPS() bool {
	tr, ok := c.httpClient.Transport.(*http.Transport)
	return strings.HasPrefix(c.apiURL, "https://") && ok && (tr.TLSClientConfig == nil || !tr.TLSClientConfig.InsecureSkipVerify)
}

func (c *Client) UploadCertificate(ctx context.Context, id int64, name, domain, leaf, key, chain string) (int64, error) {
	if !c.verifiedHTTPS() {
		return 0, fmt.Errorf("key uploads require HTTPS and verified server certificates")
	}
	fields := map[string]any{"name": name, "domainName": domain, "certFile": leaf, "keyFile": key, "chainFile": chain}
	payload := map[string]any{"certificate": fields}
	var reply struct{ Certificate struct{ ID int64 } }
	var err error
	if id == 0 {
		fields["type"] = "internal"
		fields["wildcard"] = false
		fields["description"] = ""
		if chain == "" {
			delete(fields, "chainFile")
		}
		err = c.post(ctx, "/certificates", payload, &reply)
	} else {
		err = c.put(ctx, fmt.Sprintf("/certificates/%d", id), payload, &reply)
	}
	// Upload replies can echo the entire private key.
	if err != nil || reply.Certificate.ID <= 0 || id != 0 && reply.Certificate.ID != id {
		var api *APIError
		if errors.As(err, &api) {
			return 0, fmt.Errorf("certificate upload unconfirmed (HTTP %d, %s). Inspect inventory before retrying", api.StatusCode, api.Forbidden)
		}
		return 0, fmt.Errorf("certificate upload unconfirmed. Check inventory before retrying")
	}
	return reply.Certificate.ID, nil
}
func (c *Client) DeleteCertificate(ctx context.Context, id int64) error {
	return c.delete(ctx, fmt.Sprintf("/certificates/%d", id), nil)
}
