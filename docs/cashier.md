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
- 在 web 目录运行 `npm run build:prod`，发布整个 dist 目录。独立入口位于 `web/payment/web/public/cashier.html`，页面与钱包适配位于 `web/src/cashier/`。在 server 目录运行 `go test ./plugin/cashier/... ./plugin/payment/application ./router` 验证订单隔离、路由、过期及回跳。

## 独立收银台模块

- `server/plugin/cashier` 注册会话、授权跳转、查询和确认支付的公开接口，通过 `payment/contract.Checkout` 调用已验证的支付能力。商户签名建单 `POST /public/v1/cashier/create` 继续由支付插件注册。支付插件保留令牌与订单归属校验、幂等、路由、风控、支付渠道和回调。
- `server/shared/checkout` 定义支付订单快照。收银台只对外输出展示摘要、已排序的钱包列表和主题。商户编号、应用编号和账号分数不会出现在会话响应中。
- `web/src/cashier` 通过独立 HTML 入口加载。`BrandHeader.vue` 展示品牌，`theme.js` 校验配色名称，`checkout.css` 管理主题变量。支付品牌和订单里的真实商户名称分别显示。
- `GET /public/v1/cashier/session` 首次加载返回 `theme`。轮询使用 `status_only=true`，省略主题并跳过钱包选路，客户端沿用上次完整会话的样式。

### 配置商户主题

在服务端 `config/config.yaml` 已有的 `plugin` 下合并 `cashier`，保留 `payment_config`。本机 Compose 通过 `.deploy-local/config/config.yaml` 挂载该文件。以下编号为示例，请替换为订单所属的商户和应用编号，修改后重启服务端。

~~~yaml
plugin:
  cashier:
    themes:
      - merchant_no: "1001"
        brand: "云杉商店"
        palette: "teal"
      - merchant_no: "1001"
        app_no: "APP002"
        brand: "云杉会员"
        palette: "plum"
~~~

主题按已验证订单的商户与应用精确匹配，依次选择应用配置、该商户的默认配置和系统默认值。请为每个范围配置一条完整记录。品牌名最多 24 个字符，支持 `indigo`、`teal`、`plum` 三个预设，缺省显示 Pay Gateway 和靛蓝主题。浏览器传入的商户编号、应用编号和主题参数不参与选择，页面不接受远程脚本、HTML 或 CSS。

后续商户自助配置可给 `cashier/repo.Themes` 增加持久化实现，在插件装配处替换当前的配置文件适配器。管理端写入需要使用 `/private/v1/plugin/cashier/`、Casbin 权限和商户归属校验，公开页面仅消费展示配置。
