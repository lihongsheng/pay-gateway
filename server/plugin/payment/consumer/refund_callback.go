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

var RefundCallback = &refundCallback{}

type refundCallback struct{}

func (p *refundCallback) GroupName() string {
	return groupRefundCallback
}

func (r *refundCallback) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.RefundCallbackEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	u, err := url.Parse(eventDetail.Url)
	if err != nil {
		return err
	}
	// 按原始报文恢复渠道请求，使用退款交易号定位记录，区分同一支付单下的多次退款。
	var req = &http.Request{
		Header: eventDetail.Header,
		Body:   ioutil.NopCloser(bytes.NewBuffer(eventDetail.Body)),
		Method: eventDetail.Method,
		URL:    u,
	}
	_, err = enter.ServiceApiApp.RefundService.Callback(ctx, req, eventDetail.AppNo, eventDetail.RefundTradeNo)
	if err != nil {
		l.Error("paymentCallbackErr", zap.Error(err))
	}
	return err
}

func (d *refundCallback) NotifyClose() {

}
