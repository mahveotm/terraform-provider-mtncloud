package client

import (
	"context"
	"encoding/json"
	"fmt"
)

// ObjectRef is the compact reference returned for related objects.
type ObjectRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

// Generic envelope helpers. The MTN Cloud (Morpheus) API wraps single objects in
// a named key (e.g. {"credential": {...}}) and collections in a plural key
// (e.g. {"credentials": [...]}). These helpers decode that envelope once so the
// per-area client files reduce to type definitions, payload builders, and thin
// method wrappers. They build on the low-level c.get/post/put in client.go.

// decodeEnvelope pulls a single named object out of a JSON envelope.
func decodeEnvelope[T any](env map[string]json.RawMessage, key string) (*T, error) {
	raw, ok := env[key]
	if !ok {
		return nil, &APIError{StatusCode: 500, Message: fmt.Sprintf("response missing %q key", key)}
	}
	var out *T
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("response contained null %q", key)
	}
	return out, nil
}

// getByID is for projections without a numeric ID or with their own
// identity checks. For standard managed objects use getObj.
func getByID[T any](c *Client, ctx context.Context, path, key string) (*T, error) {
	var env map[string]json.RawMessage
	if err := c.get(ctx, path, nil, &env); err != nil {
		return nil, err
	}
	return decodeEnvelope[T](env, key)
}

// decodeObject checks the wire ID before a response can replace a state
// binding. Only a create has no prior ID. Never report a bad response as 404.
func decodeObject[T any](env map[string]json.RawMessage, key string, expected int64) (*T, error) {
	var identity struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(env[key], &identity); err != nil || identity.ID <= 0 {
		if expected == 0 {
			return nil, fmt.Errorf("response did not include a valid %s ID. Check MTN inventory before retrying", key)
		}
		return nil, fmt.Errorf("response did not include a valid %s ID", key)
	}
	if expected != 0 && identity.ID != expected {
		return nil, fmt.Errorf("expected %s ID %d, got ID %d", key, expected, identity.ID)
	}
	obj, err := decodeEnvelope[T](env, key)
	if err != nil && expected == 0 {
		return nil, fmt.Errorf("MTN returned %s ID %d but the object could not be decoded. Verify this ID in inventory before retrying: %w", key, identity.ID, err)
	}
	return obj, err
}

func getObj[T any](c *Client, ctx context.Context, collection string, id int64, key string) (*T, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid %s ID %d", key, id)
	}
	var env map[string]json.RawMessage
	if err := c.get(ctx, fmt.Sprintf("%s/%d", collection, id), nil, &env); err != nil {
		return nil, err
	}
	return decodeObject[T](env, key, id)
}

// firstByName fetches GET {path}?name=&max=1 and returns the first element of the
// collection under listKey, or a 404 APIError if none match.
func firstByName[T any](c *Client, ctx context.Context, path, listKey, name string) (*T, error) {
	list, err := queryObjects[T](c, ctx, path, listKey, map[string]string{"name": name, "max": "1"})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, &APIError{StatusCode: 404, Message: fmt.Sprintf("%s %q not found", listKey, name)}
	}
	return &list[0], nil
}

// listObjects fetches a whole collection under listKey (used by test sweepers).
func listObjects[T any](c *Client, ctx context.Context, path, listKey string) ([]T, error) {
	return queryObjects[T](c, ctx, path, listKey, map[string]string{"max": "500"})
}

// Only an explicit empty collection can establish absence during reconciliation.
func queryObjects[T any](c *Client, ctx context.Context, path, listKey string, query map[string]string) ([]T, error) {
	var env map[string]json.RawMessage
	if err := c.get(ctx, path, query, &env); err != nil {
		return nil, err
	}
	list, err := decodeEnvelope[[]T](env, listKey)
	if err != nil {
		return nil, err
	}
	return *list, nil
}

// createObj requires a newly assigned positive ID.
func createObj[T any](c *Client, ctx context.Context, path, key string, body any) (*T, error) {
	var env map[string]json.RawMessage
	if err := c.post(ctx, path, body, &env); err != nil {
		if api, ok := err.(*APIError); ok {
			if api.StatusCode >= 500 {
				api.Message = "Creation outcome unknown. Check MTN inventory before retrying."
			}
			return nil, err
		}
		return nil, fmt.Errorf("could not confirm creation of %s. Check MTN inventory before retrying: %w", key, err)
	}
	return decodeObject[T](env, key, 0)
}

// updateObj binds the request path and the response to the same ID.
func updateObj[T any](c *Client, ctx context.Context, collection string, id int64, key string, body any) (*T, error) {
	if id <= 0 {
		return nil, fmt.Errorf("invalid %s ID %d", key, id)
	}
	var env map[string]json.RawMessage
	if err := c.put(ctx, fmt.Sprintf("%s/%d", collection, id), body, &env); err != nil {
		return nil, err
	}
	return decodeObject[T](env, key, id)
}
