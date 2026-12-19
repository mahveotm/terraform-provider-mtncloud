package client

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func formFlag(f *Flag) bool { return f != nil && bool(*f) }

// MTN conditions include bare checkboxes, field:value, grouped alternatives
// and matchAll::field:(a|b),other:c. Never split a grouped alternative into
// separate field names.
func formCondition(expr string, values map[string]any) (bool, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true, nil
	}
	expr, all := strings.CutPrefix(expr, "matchAll::")
	parts := strings.Split(expr, ",")
	if !strings.Contains(expr, "(") {
		parts = strings.FieldsFunc(expr, func(r rune) bool { return r == ',' || r == '|' })
	}
	matched := 0
	for _, part := range parts {
		key, want, compare := strings.Cut(strings.TrimSpace(part), ":")
		if key == "" || strings.ContainsAny(key, "|()") || strings.Contains(want, ":") {
			return false, fmt.Errorf("unsupported form condition")
		}
		val, set := values[key]
		got := fmt.Sprint(val)
		ok := set && val != nil
		if compare {
			want = strings.Trim(want, "^$'")
			if strings.HasPrefix(want, "(") && strings.HasSuffix(want, ")") {
				want = want[1 : len(want)-1]
			}
			if want == "" || strings.ContainsAny(want, "()") {
				return false, fmt.Errorf("unsupported form condition")
			}
			ok = ok && slices.ContainsFunc(strings.Split(want, "|"), func(choice string) bool { return strings.EqualFold(choice, got) })
		} else {
			switch strings.ToLower(got) {
			case "", "off", "false", "no", "0":
				ok = false
			}
		}
		if ok {
			matched++
		}
	}
	return matched > 0 && (!all || matched == len(parts)), nil
}

// A changed form must never redirect a credential into an option query.
type catalogPassword string

func normalizeField(f orderField, value any) (any, error) {
	if secret, ok := value.(catalogPassword); ok {
		if f.Type != "password" {
			return nil, fmt.Errorf("expected a password field")
		}
		value = string(secret)
	}
	switch f.Type {
	case "checkbox":
		raw, err := json.Marshal(value)
		var on Flag
		if err != nil || json.Unmarshal(raw, &on) != nil {
			return nil, fmt.Errorf("expected a checkbox value")
		}
		if on {
			return "on", nil
		}
		return "off", nil
	case "number", "byteSize":
		n, err := strconv.ParseInt(fmt.Sprint(value), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("expected an integer")
		}
		if f.MinVal != nil && n < *f.MinVal {
			return nil, fmt.Errorf("minimum is %d", *f.MinVal)
		}
		if f.MaxVal != nil && n > *f.MaxVal {
			return nil, fmt.Errorf("maximum is %d", *f.MaxVal)
		}
		return n, nil
	case "password", "text", "textarea":
		s, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("expected text")
		}
		if f.VerifyPattern != "" && s != "" {
			re, err := regexp.Compile(f.VerifyPattern)
			if err != nil {
				return nil, fmt.Errorf("unsupported MTN validation pattern")
			}
			if !re.MatchString(s) {
				return nil, fmt.Errorf("does not match the MTN form pattern")
			}
		}
	}
	return value, nil
}

func missingFormValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []int64:
		return len(x) == 0
	case []string:
		return len(x) == 0
	case []any:
		return len(x) == 0
	}
	return false
}

// Only scalar, non-credential defaults are eligible for automatic submission.
// Product adapters own structured settings such as disks and NICs.
func fieldDefault(f orderField) any {
	if f.Type == "password" {
		return nil
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(string(f.DefaultValue)))
	dec.UseNumber()
	if dec.Decode(&v) == nil {
		switch v.(type) {
		case string, json.Number, bool:
			if !missingFormValue(v) {
				return v
			}
		}
	}
	if f.Type == "checkbox" {
		return false
	}
	return nil
}

func (c *Client) validateCatalogForm(ctx context.Context, id int64, fields []orderField, req CatalogOrderRequest) (map[string]any, error) {
	input := req.Values
	values := make(map[string]any, len(fields))
	byName := make(map[string]orderField, len(fields))
	for _, f := range fields {
		k := f.FieldName
		if _, exists := byName[k]; exists {
			return nil, fmt.Errorf("duplicate field %q", k)
		}
		byName[k] = f
	}
	if err := req.version.checkSelectors(byName); err != nil {
		return nil, err
	}
	for _, k := range slices.Sorted(maps.Keys(input)) {
		f, ok := byName[k]
		if !ok {
			return nil, fmt.Errorf("unknown field %q", k)
		}
		if formFlag(f.IsHidden) || formFlag(f.IsLocked) {
			return nil, fmt.Errorf("field %q is hidden or locked", k)
		}
		v, err := normalizeField(f, input[k])
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", k, err)
		}
		values[k] = v
	}
	// Resolve dependencies independently of the display order of the form.
	for {
		changed := false
		for _, f := range fields {
			k := f.FieldName
			if _, set := values[k]; set {
				continue
			}
			visible, err := formCondition(f.VisibleOnCode, values)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", k, err)
			}
			if !visible {
				continue
			}
			v := fieldDefault(f)
			if v == nil {
				continue
			}
			values[k], err = normalizeField(f, v)
			if err != nil {
				return nil, fmt.Errorf("field %q has an invalid default: %w", k, err)
			}
			changed = true
		}
		if !changed {
			break
		}
	}
	for _, f := range fields {
		k := f.FieldName
		v, set := values[k]
		visible, err := formCondition(f.VisibleOnCode, values)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", k, err)
		}
		if !visible {
			if set {
				return nil, fmt.Errorf("field %q is inactive for the selected options", k)
			}
			continue
		}
		conditional, err := formCondition(f.RequireOnCode, values)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", k, err)
		}
		if missingFormValue(v) {
			if formFlag(f.Required) || formFlag(f.NoBlank) || (f.RequireOnCode != "" && conditional) {
				return nil, fmt.Errorf("required field %q is missing", k)
			}
			continue
		}
		if f.Type == "select" || f.Type == "radio" {
			if err := c.validateChoice(ctx, id, byName[k], byName, values); err != nil {
				return nil, fmt.Errorf("field %q: %w", k, err)
			}
		}
	}
	// Check normalized defaults after resolving visibility. Never override a
	// locked field or silently accept a new topology.
	for key, want := range req.lockedNumbers {
		f := byName[key]
		if f.Type != "number" || !formFlag(f.IsLocked) || values[key] != want {
			return nil, fmt.Errorf("expected %q to be locked to %d", key, want)
		}
	}
	return values, nil
}

// Never append the entire config to a GET. Only placement and declared
// non-secret choice dependencies can be used by an option source.
func (c *Client) validateChoice(ctx context.Context, id int64, f orderField, fields map[string]orderField, values map[string]any) error {
	if f.ID <= 0 {
		return fmt.Errorf("missing option type ID")
	}
	q := map[string]string{}
	dependency, _, _ := strings.Cut(f.DependsOnCode, ":")
	for key, v := range values {
		switch fields[key].Type {
		case "group", "cloud", "resourcePool":
			q[key] = fmt.Sprint(v)
			if key == "resourcepool" {
				q["config.customOptions.resourcepool"] = q[key]
			}
		case "typeahead":
			// MTN lists every hub unless the selected router IDs are
			// supplied as a comma-separated dependency. Never send free text.
			if key == dependency {
				ids, ok := v.([]int64)
				if !ok || len(ids) == 0 {
					return fmt.Errorf("expected numeric IDs for dependency %q", key)
				}
				parts := make([]string, len(ids))
				for i, id := range ids {
					if id <= 0 {
						return fmt.Errorf("invalid ID for dependency %q", key)
					}
					parts[i] = strconv.FormatInt(id, 10)
				}
				q[key] = strings.Join(parts, ",")
				q["config.customOptions."+key] = q[key]
			}
		case "select", "radio", "checkbox":
			if key == dependency {
				q[key] = fmt.Sprint(v)
				q["config.customOptions."+key] = q[key]
			}
		}
	}
	opts, err := c.readCatalogOptions(ctx, id, f.CatalogField, q)
	if err != nil {
		return err
	}
	want := fmt.Sprint(values[f.FieldName])
	if slices.ContainsFunc(opts, func(o CatalogOption) bool { return o.Value == want }) {
		return nil
	}
	return fmt.Errorf("value is unavailable in the current MTN form. Check placement and dependent choices")
}
