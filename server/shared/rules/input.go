package rules

import "slices"

type ValueType string

const (
	StringValue  ValueType = "string"
	IntegerValue ValueType = "integer"
)

// InputValue carries one scalar. Readers and JSON arguments share the same representation.
type InputValue struct {
	Type  ValueType
	Value any
}

func input[T string | int64](v T) InputValue {
	switch x := any(v).(type) {
	case string:
		return InputValue{StringValue, x}
	case int64:
		return InputValue{IntegerValue, x}
	default:
		panic("unsupported scalar")
	}
}

type operatorSpec struct {
	method string
	list   bool
	run    func(InputValue, []InputValue) bool
}

// Only these method names may appear in generated Expr and Grule calls.
var operators = map[string]operatorSpec{
	"in":               {"In", true, Functions{}.In},
	"not_in":           {"NotIn", true, Functions{}.NotIn},
	"equal":            {"Equal", false, Functions{}.Equal},
	"not_equal":        {"NotEqual", false, Functions{}.NotEqual},
	"less":             {"Less", false, Functions{}.Less},
	"less_or_equal":    {"LessOrEqual", false, Functions{}.LessOrEqual},
	"greater":          {"Greater", false, Functions{}.Greater},
	"greater_or_equal": {"GreaterOrEqual", false, Functions{}.GreaterOrEqual},
}

func (Functions) In(current InputValue, choices []InputValue) bool {
	return slices.Contains(choices, current)
}
func (f Functions) NotIn(current InputValue, choices []InputValue) bool {
	return !f.In(current, choices)
}
func (Functions) Equal(current InputValue, args []InputValue) bool { return current == args[0] }
func (f Functions) NotEqual(current InputValue, args []InputValue) bool {
	return !f.Equal(current, args)
}
func (Functions) Less(current InputValue, args []InputValue) bool {
	return current.Value.(int64) < args[0].Value.(int64)
}
func (Functions) LessOrEqual(current InputValue, args []InputValue) bool {
	return current.Value.(int64) <= args[0].Value.(int64)
}
func (Functions) Greater(current InputValue, args []InputValue) bool {
	return current.Value.(int64) > args[0].Value.(int64)
}
func (Functions) GreaterOrEqual(current InputValue, args []InputValue) bool {
	return current.Value.(int64) >= args[0].Value.(int64)
}
