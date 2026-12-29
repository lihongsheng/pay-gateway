package domain

import (
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	sdkdto "github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

// 登录限制和收款限制都能独立阻止路由，任一命中时都不允许使用该账户。
func TestAccountLimitTruthTable(t *testing.T) {
	for _, tc := range []struct{ user, pay, allow bool }{{false, false, true}, {false, true, false}, {true, false, false}, {true, true, false}} {
		got := (&BaseLimitRule{}).Match(&dto.RuleConditions{UserLimit: tc.user, PaymentLimit: tc.pay})
		require.Equal(t, tc.allow, got, "user=%t pay=%t", tc.user, tc.pay)
	}
	for _, tc := range []struct {
		max, success int64
		excluded     []string
		allow        bool
	}{
		{0, 10, nil, true}, {2, 1, nil, true}, {2, 2, nil, false}, {2, 3, nil, false},
		{2, 1, []string{"other"}, true}, {2, 1, []string{"other", "acct"}, false},
	} {
		got := (&RequestLimitRule{}).Match(&dto.RuleConditions{AccountNO: "acct", FilterAccountNO: tc.excluded, MaxLimit: tc.max, RequestSuccess: tc.success})
		require.Equal(t, tc.allow, got, "%+v", tc)
	}
}

// 仅测试模式下的指定模拟账号触发限制。其他组合必须正常调用驱动，尤其不能影响生产环境。
func TestPaymentLimitSimulationIsScoped(t *testing.T) {
	const simulated = "P6b5e44d8e7c00"
	for _, tc := range []struct {
		test    bool
		account string
		limited bool
	}{
		{true, simulated, true}, {false, simulated, false}, {true, "ordinary", false}, {false, "ordinary", false},
	} {
		store := &paymentStore{}
		driver := &paymentDriver{response: &sdkdto.PayResponse{Status: payment.Status_Pending}}
		account := testAccount()
		account.AccountNo = tc.account
		port := accountPort{account: account}
		svc := NewPaymentService(Dependencies{Test: tc.test, Risk: testGate{action: "approved"}, PaymentOrderRepo: store, PaymentAccountRepo: port, Channels: channelPort{pay: driver}}, port)
		_, order, err := svc.Payment(t.Context(), nil, paymentRequest(), testApp(), callbackURL)
		if tc.limited {
			require.ErrorContains(t, err, "正在重试")
			require.Nil(t, driver.request)
			require.Equal(t, payment.Status_TempFailed, order.Status)
			require.EqualValues(t, enum.MaxRetryPaymentDefault+1, order.Retry)
		} else {
			require.NoError(t, err)
			require.NotNil(t, driver.request)
			require.Equal(t, payment.Status_Pending, order.Status)
		}
	}
}

// 对同一订单号，应用和业务类型都应隔离锁的命名空间。
func TestOrderLockNamespaces(t *testing.T) {
	p, r := &paymentService{}, &refundService{}
	keys := map[string]bool{}
	for _, app := range []string{"first", "second"} {
		for _, key := range []string{p.getPaymentLockKey("order", app), r.getRefundLockKey("order", app)} {
			require.NotContains(t, keys, key)
			keys[key] = true
		}
	}
}

// 延迟到达的退款通知应采用渠道成功时间，不能把通知接收时间当成退款完成时间。
func TestRefundCallbackPreservesChannelTime(t *testing.T) {
	_, store, driver, deps := refundFixture()
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	driver.callback.SuccessTime = at
	_, got, err := NewRefundService(deps).Callback(t.Context(), nil, "rt", testApp(), nil, nil)
	require.NoError(t, err)
	require.Equal(t, at, got.SuccessTime)
	require.Equal(t, at, store.saved.SuccessTime)
}

// 查单只补齐缺失的渠道流水号，不得用另一条流水覆盖此前确认的关联关系。
func TestQueryPreservesExternalTradeReference(t *testing.T) {
	for _, tc := range []struct {
		saved, incoming, want string
		writes                int
	}{
		{"", "", "", 0}, {"", "new", "new", 1}, {"saved", "", "saved", 0}, {"saved", "other", "saved", 0},
	} {
		store := &paymentStore{order: pendingOrder()}
		store.order.OutMchTradeNo = tc.saved
		driver := &paymentDriver{query: &sdkdto.PayDetail{Status: payment.Status_Pending, TradeNo: tc.incoming}}
		got, err := makePayment(store, driver).Query(t.Context(), &public.QueryPaymentRequest{OrderNo: "order"}, testApp())
		require.NoError(t, err)
		require.Equal(t, tc.want, got.OutMchTradeNo)
		require.Equal(t, tc.writes, store.updates)
		require.NotContains(t, store.changes, "status")
	}
}

// 中信和诚信付的成功回调都要核对交易号、币种和金额。重复回调不能再次写入已确认的订单。
func TestStrictPaymentCallbackReferences(t *testing.T) {
	for _, ch := range []channel.Channel{channel.Channel_Citic, channel.Channel_Chengxinfu} {
		t.Run(ch.String(), func(t *testing.T) {
			store := &paymentStore{order: pendingOrder()}
			account := testAccount()
			account.Channel = ch.String()
			driver := &paymentDriver{}
			svc := NewPaymentService(Dependencies{PaymentOrderRepo: store, PaymentAccountRepo: accountPort{account: account}, Channels: channelPort{pay: driver}}, nil)
			for _, tc := range []struct {
				no, currency string
				total        int64
			}{
				{"other", "CNY", 500}, {"trade", "USD", 500}, {"trade", "CNY", 499},
			} {
				driver.callback = &sdkdto.CallbackPayDetail{OrderNo: tc.no, Status: payment.Status_Success, PayAmount: sdkdto.Amount{Currency: tc.currency, Total: tc.total}}
				_, _, _, err := svc.Callback(t.Context(), nil, testApp(), "order")
				require.ErrorContains(t, err, "不匹配")
				require.Zero(t, store.updates)
			}
			driver.callback = &sdkdto.CallbackPayDetail{OrderNo: "trade", Status: payment.Status_Success, PayAmount: sdkdto.Amount{Currency: "CNY", Total: 500}}
			for range 2 {
				_, got, _, err := svc.Callback(t.Context(), nil, testApp(), "order")
				require.NoError(t, err)
				require.Equal(t, payment.Status_Success, got.Status)
				store.order = got
			}
			require.Equal(t, 1, store.updates)
		})
	}
}
