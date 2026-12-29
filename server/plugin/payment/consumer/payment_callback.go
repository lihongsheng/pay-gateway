package consumer

// 处理微信或者支付宝的回调
import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
	"io/ioutil"
	"net/http"
	"net/url"
)

var PaymentCallback = new(paymentCallback)

type paymentCallback struct{}

func (p *paymentCallback) GroupName() string {
	return groupPaymentCallback
}
func (p *paymentCallback) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentCallbackEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	u, err := url.Parse(eventDetail.Url)
	if err != nil {
		return err
	}
	// 还原请求头和原始正文供渠道驱动验签，复用同步回调的订单校验与状态更新逻辑。
	var req = &http.Request{
		Header: eventDetail.Header,
		Body:   ioutil.NopCloser(bytes.NewBuffer(eventDetail.Body)),
		Method: eventDetail.Method,
		URL:    u,
	}
	_, err = enter.ServiceApiApp.PaymentService.Callback(ctx, req, eventDetail.AppNo, eventDetail.OrderNo, eventDetail.IsTest)
	if err != nil {
		l.Error("paymentCallbackErr", zap.Error(err))
	}
	return err
}

func (p *paymentCallback) NotifyClose() {

}
