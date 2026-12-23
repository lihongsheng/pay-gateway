package rules

import (
	"encoding/json"
	"slices"
)

// The editor and request validators share the enum values of the embedded schema.
var choices = func() map[string][]string {
	var doc struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(schemaJSON, &doc); err != nil {
		panic(err)
	}
	values := map[string][]string{}
	for _, id := range []string{"country", "device", "payment_method"} {
		values[id] = doc.Defs[id+"Value"].Enum
		if len(values[id]) == 0 {
			panic("missing enum for " + id)
		}
	}
	return values
}()

func Choices(id string) []string        { return slices.Clone(choices[id]) }
func ValidChoice(id, value string) bool { return slices.Contains(choices[id], value) }
