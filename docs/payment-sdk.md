# 支付配置联调

网关通过 go.mod 固定 payment-sdk 的 Git 提交版本，构建时无需检出同级 SDK 仓库。

支付账户编辑页从 SDK 注册表读取 Schema，提交前使用共享 TypeScript 核心校验。服务端对所有渠道使用 SDK ValidateConfig 复核。程心付和中信支付回调同步核单，中信透传加密报文和签名头。中信退款使用查询。

## 更新前端

网关把 SDK 的 TypeScript 核心和 Vue 示例放在 web/src/plugin/payment/components/schema-form，直接使用相对路径导入。React 示例仅在 SDK 中维护。

在 pay-gateway/web 下运行以下 PowerShell 命令同步和验证源码。

```powershell
$source = '../../payment-sdk/schema-form/examples'
foreach ($file in 'core.ts','SchemaForm.vue','SchemaField.vue') {
  Copy-Item -LiteralPath (Join-Path $source $file) -Destination 'src/plugin/payment/components/schema-form'
}
npm ci
npm run build:prod
```

## 后端验证

在 server 目录执行以下命令。

```sh
go build ./...
go test ./router ./utils/casbin ./plugin ./service/install
```
