package queue

import (
	"context"
)

type Handler interface {
	// Message 消费消息
	Message(ctx context.Context, msg string) error
	// NotifyClose 退出通知
	NotifyClose()
}
