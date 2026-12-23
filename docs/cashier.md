# 托管收银台

参考 [Hyperswitch 的支付流程](https://github.com/juspay/hyperswitch-docs/blob/main/about-hyperswitch/sdk-payment-flows.md)，将创建订单、获取可用支付方式、用户确认和服务端确认分开。订单、路由、风控、钱包授权及通知均由 pay-gateway 处理。

## 商户接入

1. 为商户应用启用微信或支付宝 JSAPI 账户，配置钱包授权回调域名和渠道通知地址。渠道必须同时支持支付和用户授权。配置手机可访问的 HTTPS WebHost，使用自定义域名时将代理前缀下的静态资源和公开接口一并转发。
2. 商户服务端按现有签名规则调用 `POST /public/v1/cashier/create`。下例为业务请求体，金额以分计，过期时间省略时使用网关默认值。

```json
{
  "app_no": "替换为应用编号",
  "order": {
    "country": "CN",
    "order_no": "SHOP202612230001",
    "subject": "随行咖啡杯",
    "desc": "雾蓝 450 mL × 1",
    "amount": { "total": 12800, "currency": "CNY" },
    "create_at": "2026-12-23T10:00:00+08:00"
  },
  "notify_url": "https://shop.example/pay/notify",
  "redirect_url": "https://shop.example/orders/SHOP202612230001"
}
```

3. 将用户带到响应中的 `data.open_url`，即 `/payment/web/public/cashier.html` 加订单参数。链接和二维码均可访问订单，避免写入分析系统、第三方制码服务或公开日志。
4. 用户在普通浏览器扫码，或直接在微信、支付宝内打开链接。钱包授权后需用户再次确认金额。付款成功后可手动返回商户。商户履约以验签后的异步通知或服务端查单为准。

账单国家由商户在 `order.country` 提供。收银台按授权钱包识别设备，扫码时使用微信或支付宝客户端作为支付设备。

## 会话与升级

- `GET /public/v1/cashier/session` 使用 `token` 和 `order_no`，返回应用名、订单摘要、金额、服务端时间、到期时间、状态及可用钱包。微信为 2，支付宝为 1。轮询传 `status_only=true` 跳过路由筛选。只有成功订单返回合法的商户返回地址。
- `GET /public/v1/cashier/redirect` 按订单金额、币种和账户规则选择授权渠道。`GET /public/v1/aggregate/user/auth` 交换钱包身份。`POST /public/v1/cashier/payment` 使用服务端订单金额并复用风控、路由和幂等占单。取消钱包后在同一页面继续支付会复用原预支付参数。
- 钱包回调只触发查单。页面在后台暂停轮询，连续查询三分钟后可手动继续。付款结果未明确时不要重复创建订单。
- 前后端需要同时发布。旧版仅绑定应用的收银台令牌不再有效。对未过期订单，使用相同应用、订单号、金额和币种重新签名调用创建接口并替换旧链接。过期订单请重新下单。
- 在 web 目录运行 `npm run build:prod`，发布整个 dist 目录。独立入口位于 `web/payment/web/public/cashier.html`，页面与钱包适配位于 `web/src/cashier/`。在 server 目录运行 `go test ./plugin/payment/application -run TestCheckoutSession` 验证订单隔离、路由、过期及回跳。
