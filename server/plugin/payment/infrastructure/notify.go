package infrastructure

import (
	"context"
	"errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/utils"
	"time"
)

// Notify 只负责发送一次商户回调并返回 HTTP 状态码，重试轮次和结果落库由应用层决定。
func Notify(ctx context.Context, url string, payload any) (int, error) {
	resp, err := utils.HttpJsonPost(ctx, url, payload, 30*time.Second)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return 0, err
	}
	if resp == nil {
		return 0, errors.New("empty callback response")
	}
	return resp.StatusCode, nil
}
