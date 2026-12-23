package plugin

import (
	"fmt"
	"reflect"
)

// Provider publishes independent adapters before any plugin starts consuming them.
type Provider interface{ Provide(InitContext) error }
type contracts struct {
	values map[reflect.Type]any
	sealed bool
}

// Provide registers a single implementation of a public contract during startup.
func Provide[T any](ctx InitContext, value T) error {
	key := reflect.TypeFor[T]()
	if ctx.contracts == nil || ctx.contracts.sealed {
		return fmt.Errorf("registration closed for %v", key)
	}
	if key.Kind() != reflect.Interface || any(value) == nil {
		return fmt.Errorf("expected non-nil implementation for interface %v", key)
	}
	v := reflect.ValueOf(value)
	if v.Kind() == reflect.Pointer && v.IsNil() {
		return fmt.Errorf("nil provider for %v", key)
	}
	if _, exists := ctx.contracts.values[key]; exists {
		return fmt.Errorf("duplicate provider for %v", key)
	}
	ctx.contracts.values[key] = value
	return nil
}

// Resolve is for plugin assembly only. Pass the resulting dependency to constructors.
func Resolve[T any](ctx InitContext) (T, bool) {
	if ctx.contracts == nil || !ctx.contracts.sealed {
		var zero T
		return zero, false
	}
	v, ok := ctx.contracts.values[reflect.TypeFor[T]()].(T)
	return v, ok
}
