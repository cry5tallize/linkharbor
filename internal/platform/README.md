# 内容平台 SDK

本目录集中维护 LinkHarbor 的内部平台 SDK，共用根目录 `go.mod`，仅供当前 Go 模块使用。

| 包 | 职责 |
| --- | --- |
| [`xhs`](xhs/README.md) | 小红书 PC 接口、响应解析、媒体规范化 |
| `xhs/core` | 小红书签名、Cookie/Session、DS/RAP 与传输 |
| [`douyin`](douyin/README.md) | 抖音 Web 接口、签名、Cookie、msToken 与响应类型 |
| [`ks`](ks/README.md) | 快手作品、作者、账号与直播接口 |
| [`ks/sign`](ks/sign/README.md) | 快手签名实现 |

导入入口：

```go
import (
    "github.com/cry5tallize/linkharbor/internal/platform/douyin"
    "github.com/cry5tallize/linkharbor/internal/platform/ks"
    "github.com/cry5tallize/linkharbor/internal/platform/xhs"
)
```

SDK 负责协议请求与解码，只依赖自身实现、第三方库及共享的 `internal/content` 模型。账号租约、凭据版本、任务调度、应用缓存、存储与 Wails 入口归应用层；`internal/adapters` 把业务模块声明的请求和接口转换为 SDK 调用。SDK 之间不相互依赖，也不依赖应用业务模块。

`internal/system` 提供路径、数据锁、DPAPI 和系统文件管理能力；代理供应商 SDK 位于 `internal/proxy/juliangip`。平台编号、来源识别和作者 ID 形状仍由业务叶子包 `internal/modules/site` 管理。抖音桌面接入位于 `internal/adapters/douyin`；作品、作者发布列表和综合作品搜索已接入统一流程，真实平台与原生验收状态见 [实施台账](../../docs/16-douyin-integration-plan.md)。

三个 SDK 保留原有配置、签名和传输语义：XHS 的 `Close() error`、Douyin 的 `Close()` 以及 KS 由 Adapter 管理的传输关闭权保持原样。共享模型的 JSON 字段、快照和媒体候选 ID 保持兼容。`resources`、`profiles`、`testdata` 随所属 SDK 存放。

在仓库根目录运行离线验证：

```powershell
go test ./internal/platform/... ./internal/proxy/... ./internal/system/... ./internal/architecture
go test ./internal/adapters/... ./internal/modules/search ./internal/modules/userspace
```

SDK 的签名与查询向量使用已提交夹具，常规测试不需要上游 Python/JavaScript 源码。重新生成向量时，分别通过 `XHS_REFERENCE_ROOT` 或 `KS_REFERENCE_ROOT` 指定上游源码根目录。工具只用于开发期，不是 SDK 运行依赖。
