package client

import (
	"encoding/json"
	"reflect"
	"strings"
)

// Flag is a boolean on the MTN response wire. Optional fields use *Flag so
// absent/null stays distinct from an explicit false. Requests use plain bool.
type Flag bool

func (f *Flag) UnmarshalJSON(data []byte) error {
	value := string(data)
	if len(data) > 0 && data[0] == '"' {
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		value = strings.ToLower(strings.TrimSpace(value))
	}
	switch value {
	case "true", "on", "yes", "1":
		*f = true
	case "false", "off", "no", "0":
		*f = false
	default:
		// encoding/json adds the field path. Never echo the raw value.
		return &json.UnmarshalTypeError{Value: "invalid MTN flag", Type: reflect.TypeFor[bool]()}
	}
	return nil
}
