package plugin

import (
	"fmt"
	"reflect"
)

// Provider 在各插件开始解析依赖之前注册可供其他插件调用的实现。
type Provider interface {
	// Provide 在服务装配前注册跨插件契约，返回错误会终止初始化。
	Provide(InitContext) error
}
type contracts struct {
	values map[reflect.Type]any
	sealed bool
}

// Provide 按接口类型注册实现，同一接口只允许一个提供方。
func Provide[T any](ctx InitContext, value T) error {
	key := reflect.TypeFor[T]()
	if ctx.contracts == nil || ctx.contracts.sealed {
		return fmt.Errorf("registration closed for %v", key)
	}
	if key.Kind() != reflect.Interface || any(value) == nil {
		return fmt.Errorf("expected non-nil implementation for interface %v", key)
	}
	// 接口可能包着一个值为 nil 的指针，此时接口本身仍不等于 nil。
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

// Resolve 仅在装配阶段解析契约，业务服务通过构造函数接收解析出的依赖。
func Resolve[T any](ctx InitContext) (T, bool) {
	if ctx.contracts == nil || !ctx.contracts.sealed {
		var zero T
		return zero, false
	}
	v, ok := ctx.contracts.values[reflect.TypeFor[T]()].(T)
	return v, ok
}
