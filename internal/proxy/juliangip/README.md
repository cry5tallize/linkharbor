# 巨量 IP Go SDK

独立的按量付费代理提取 SDK，不依赖快手代码，也不自动读取环境变量。固定使用 JSON 返回格式。

内部导入路径：`github.com/cry5tallize/linkharbor/internal/proxy/juliangip`。

```go
client, err := juliangip.NewClient(juliangip.Config{
    Endpoint:  "https://v2.api.juliangip.com/company/postpay/getips",
    TradeNo:   os.Getenv("JULIANGIP_TRADE_NO"),
    Sign:      os.Getenv("JULIANGIP_SIGN"),
    AutoWhite: true,
})
if err != nil {
    return err
}

proxy, err := client.Acquire(ctx)
if err != nil {
    return err
}
proxyURL, err := proxy.URL()
```

批量获取使用 `client.Fetch(ctx, count)`，当前允许 1 到 200，并要求服务端实际返回相同数量；具体接口若限制为 100，应遵守该接口较小的上限。SDK 使用供应商支持的 POST 表单，避免将签名放进请求 URL。它会覆盖 `trade_no`、`sign`、`num`、`pt`、`result_type` 和 `auto_white`，Endpoint 上已有参数也会随表单提交。`result_type` 固定为 `json`，仅支持 `pt=1` 的 HTTP(S) 代理。

白名单授权设置 `AutoWhite: true`，只需要返回的 `ip:port`。若订单使用固定账密，则保持 `AutoWhite: false` 并同时配置 `Username` 和 `Password`；`Proxy.URL()` 会生成带认证信息的标准 HTTP 代理 URL，密码不会参与 `Proxy` 的 JSON 序列化。代理地址严格接受 IP 字面量和端口，不接受域名或 URL 片段。

默认 API 超时 10 秒，同一 SDK 实例按文档中较保守的 10 次/秒限制请求。该限制无法约束其他进程或 SDK 实例。业务错误可通过 `errors.As(err, *APIError)` 取得 `Code`、`Message`；错误文本不会包含签名或完整 API URL。

供应商文档展示 HTTP URL，但签名属于凭据。SDK 默认拒绝 HTTP Endpoint；只有供应商明确不支持 HTTPS 且风险可接受时，才能设置 `AllowInsecureHTTP: true`。
