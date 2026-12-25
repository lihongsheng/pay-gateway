package log_test

import (
	"context"
	"os"

	"github.com/lihongsheng/pay-gateway/log"
	"github.com/lihongsheng/pay-gateway/middleware"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Example_logger_WithContext 展示如何使用 WithContext 自动添加 trace_id
func Example_logger_WithContext() {
	// 仅输出确定的字段，便于验证上下文中的追踪标识。
	encoder := zapcore.NewJSONEncoder(zapcore.EncoderConfig{MessageKey: "msg"})
	core := zapcore.NewCore(encoder, zapcore.AddSync(os.Stdout), zapcore.InfoLevel)
	logger := log.NewZapLogger(zap.New(core)).WithValuer(log.DefaultValuers()...)

	// 创建一个带有 trace_id 的 context
	ctx := context.Background()
	ctx = middleware.SetTraceIDToContext(ctx, "test-trace-id-12345")
	ctx = middleware.SetRequestIDToContext(ctx, "test-request-id-67890")

	// 使用 WithContext 获取带有 trace 信息的 logger
	tracedLogger := logger.WithContext(ctx)

	// 打印日志，会自动包含 trace_id 和 request_id
	tracedLogger.Info("这是一条带有 trace_id 的日志",
		"key1", "value1",
		"key2", "value2")

	// Output:
	// {"msg":"这是一条带有 trace_id 的日志","trace_id":"test-trace-id-12345","request_id":"test-request-id-67890","key1":"value1","key2":"value2"}
}

// Example_usage_in_service 展示在 service 层如何使用
func Example_usage_in_service() {
	// 假设 logger 已经通过依赖注入传入
	logger := log.Nop()

	// 处理请求时
	ctx := context.Background()
	// trace_id 已经由中间件设置好了

	// 在 service 中获取带有 trace 的 logger
	tracedLogger := logger.WithContext(ctx)
	tracedLogger.Info("处理业务逻辑", "user_id", 123)

	// 结构化日志
	tracedLogger.Info("用户操作完成", "user_id", 123, "action", "login")
}

// Example_with_structured_fields 展示结构化日志使用
func Example_with_structured_fields() {
	logger := log.Nop()
	ctx := context.Background()

	// 添加多个字段
	userLogger := logger.WithContext(ctx).With(
		"user_id", 123,
		"role", "admin",
		"tenant_id", "tenant-abc",
	)

	// 之后使用时会自动包含所有这些字段
	userLogger.Info("用户登录")
	userLogger.Warn("用户尝试敏感操作")
}
