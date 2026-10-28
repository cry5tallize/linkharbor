# 快手 Go 工具

Go 1.22+，无需 Python 或 Node.js。纯 Go 的客户端与命令行工具，覆盖**直播流**和**作品**两条线。

> **本仓库中的定位**：这个目录是从上游 `streamget-go` 收录进来的独立库，包路径已改为
> `github.com/cry5tallize/xhs_spider_desktop/internal/ks/...`。本仓库只调用它的库接口，
> **没有收录 `cmd/ks` 命令行工具**，因此下文「启动」「命令行」两节是上游用法，在本仓库不适用；
> 应用侧的接入方式见 `internal/adapters/ks`。

请求默认按 Chrome 的 TLS 握手与请求头发送（`utls`，纯 Go、无 cgo、不启动外部进程）；`__NS_hxfalcon` 签名也是纯 Go 复刻，不依赖浏览器或 Node。需要退回标准库握手时，把 `Config.Transport` 换成 `kuaishou.StdTransport(...)`。

## 功能总览

### 命令行

| 命令 | 用途 | 登录态 |
| --- | --- | --- |
| `ks whoami` | 用 Cookie 反查它属于哪个账号，兼作失效检测 | 直播站或 www 任一 |
| `ks userinfo -uid <uid>` | 查主播名称与是否开播 | 公开 |
| `ks fetch-stream-url -url <房间链接>` | 取直播流地址：FLV 多编码多画质 / HLS | 公开 |
| `ks work -url <链接｜分享文案｜photoId>` | 解析单个作品（视频或图集） | 视频公开；图集需直播站会话 |
| `ks user-works -eid <eid>` | 翻页列出某作者的作品 | **需 www 会话** |

### 库

| 包 | 能力 |
| --- | --- |
| [`kuaishou`](kuaishou/README.md) | 账号反查（`WhoAmI`）；直播查询与选流；作品详情、评论、作者作品、搜索、推荐流；媒体下载链接（`Work.MediaURLs`）；限流、风控识别、凭证新鲜度 |
| [`sign`](sign/README.md) | `__NS_hxfalcon`（sig4）纯算签名，含 JS 值语义与直播站路径映射 |
| [`juliangip`](juliangip/README.md) | 巨量 IP 代理池 SDK |

### 请求层能力

| 能力 | 说明 |
| --- | --- |
| Chrome TLS 握手 | `utls` 复刻 ClientHello/ALPN，默认开启，无需构建标签 |
| 请求头画像 | 区分 XHR 与文档导航；GET 不带 `Origin`；`kww` 只给 XHR；`Content-Type` 只在有 body 时出现 |
| 真实签名 | 自动注入 `__NS_hxfalcon` + `caver=2`；www 与直播站各持一个签名器（引擎版本号不同） |
| 重新签名 | 每次重试都重新签：令牌含调用计数与时间戳，重放旧令牌本身就是特征 |
| 限流 | 令牌桶（`RequestsPerSecond` / `Burst`），未配置时不限速 |
| 退避 | 指数退避带抖动；风控与 429 **永不重试** |
| 风控识别 | `400002`、直播 `result:2`、GraphQL captcha → 可判别错误（`ErrRiskControl`） |
| 业务错误识别 | `109` → `ErrLoginRequired`（并说明缺哪个 Cookie）；`1040` → `ErrWorkUnavailable` |
| 凭证新鲜度 | `kwscode`/`kwssectoken` 过期后不再发送；`Client.CookieHealth()` 报告状态 |
| 压缩解码 | `gzip` / `deflate` / `br` / `zstd`，与 Chrome 声明的 `Accept-Encoding` 一致 |
| 代理 | 显式 `-proxy` 或巨量 IP 池；一次命令内固定出口 |

## 作为库使用

库只负责**解析出下载链接**；下载、去重、落盘是应用层的事。三步就是批量：

```go
client, err := kuaishou.NewClient(kuaishou.Config{
	Cookie:            os.Getenv("KUAISHOU_COOKIE"),
	RequestsPerSecond: 1, // 建议显式设置
	MaxRetries:        2,
})

ctx := context.Background()

// 1. 枚举：作者的作品（需要 www 会话）
works, err := client.AllUserWorks(ctx, "3xgqbnzwbmekmqm", 50)

// 2. 每个作品取链接：图集给全部图片，视频给可播放地址
for _, work := range works {
	for _, url := range work.MediaURLs() {
		// 交给自己的下载队列
	}
}
```

单个作品用 `client.FetchWork(ctx, ref)`，`ref` 来自 `kuaishou.ParseWorkInput(用户粘贴的内容)`——它认得作品页、直播站作品页、分享短链、整条分享文案和裸 photoId。

**自己构造 `WorkRef` 时注意 `EID`**：图集只能从直播站单作品接口取，而该接口要求 `WorkRef.EID` 等于作品作者。`ParseWorkInput` 会从 `/u/<eid>/<photoId>` 三段链接里自动填；只填 `ID` 时图集必然失败并返回 `ErrWorkAuthorRequired`（视频不受影响）。

| 需求 | 方法 |
| --- | --- |
| 作者全部作品 | `AllUserWorks(ctx, eid, limit)` |
| 关键词搜索 | `AllSearchWorks(ctx, keyword, limit)` |
| 推荐流 | `HotFeed(ctx, cursor)`，单页，翻页自己控制 |
| 单个作品 | `FetchWork(ctx, ref)` |
| 作品评论 | `AllComments(ctx, photoID, limit)` |
| 下载链接 | `work.MediaURLs()` |
| 账号自检 | `WhoAmI(ctx)` |

`MediaURLs` 的排序是有意义的：图集按发布顺序，视频把 `video_url` 放第一位、其余按码率降序并去重，所以取第一条就是最好的那条。

并发是安全的：`Client` 可被多个 goroutine 共用，限流器与签名器内部都有锁。取消传 `context`。命中风控返回 `ErrRiskControl`，不要立刻重试。

**前提**：`AllUserWorks`、`AllSearchWorks`、`HotFeed` 都需要 www 会话。开跑前先 `WhoAmI` 确认 Cookie 有效。

完整可编译示例见 [`kuaishou/example_test.go`](kuaishou/example_test.go)。

## 启动

以下 PowerShell 命令在 `go/` 目录执行：

```powershell
if (-not (Test-Path -LiteralPath .env)) { Copy-Item .env.example .env }
notepad .env
go build -o ks.exe ./cmd/ks
.\ks.exe --help
```

在环境文件中填写自己的合法账户凭据，不要将 Cookie 放进命令行或提交到 Git：

```dotenv
KUAISHOU_COOKIE='这里填写单行 Cookie'
KUAISHOU_PROXY=

# 使用代理池时填写，sign 是最终签名，不是用于计算签名的 API Key
JULIANGIP_ENDPOINT=https://v2.api.juliangip.com/company/postpay/getips
JULIANGIP_ALLOW_INSECURE_HTTP=false
JULIANGIP_TRADE_NO=
JULIANGIP_SIGN=
JULIANGIP_USERNAME=
JULIANGIP_PASSWORD=
```

只有 CLI 的在线模式加载 dotenv。进程环境变量优先，包括显式存在的空变量；默认 `.env` 不存在可以继续，显式 `-env` 文件不存在或格式错误则报错。库本身不自动读取环境文件。

### Cookie 需要哪一份

平台按站点隔离会话票据，一份 Cookie 只对签发它的站点有效：

| Cookie 键 | 作用域 | 缺失时的影响 |
| --- | --- | --- |
| `kuaishou.live.web_st` / `_ph` | 直播站 | `user-works` 的图集回退、直播站单作品接口不可用 |
| `kuaishou.server.webday7_st` / `_ph` | www | `user-works`、`search`、`feed/hot` 全部返回 `109` |
| `kwfv1` | 两站 | 作为 `kww` 请求头发送 |
| `kwscode` / `kwssectoken` | 两站 | 6 分钟寿命；过期后本工具停发，不会续期 |

要同时用直播和 www 功能，Cookie 里两套票据都得有——从 `www.kuaishou.com` 登录后复制通常两份都有。填好后先跑一次 `ks whoami` 确认它能用。

### 通用参数

所有在线命令都接受这几个参数：

| 参数 | 作用 |
| --- | --- |
| `-env` | dotenv 文件，默认 `.env`。默认文件不存在可以继续；显式指定但不存在或格式错误则报错 |
| `-proxy` | 显式 HTTP/HTTPS 代理；不传时取 `KUAISHOU_PROXY`；显式传空值会清除该配置 |
| `-juliangip` | 从巨量 IP 池提取一个代理，与显式 `-proxy` 互斥，离线模式忽略 |
| `-timeout` | 一次命令的网络总超时，默认 `20s`；不中断本地解析 |
| `-dump-dir` | 保存原始响应或载荷。`work` 也支持；`user-works` 暂不支持 |

参数放在子命令之后，`-h` 查看帮助。成功与帮助退出码为 0，失败为非零；PowerShell 用 `$LASTEXITCODE` 查看。

## 当前账号

```powershell
.\ks.exe whoami
```

用当前 Cookie 反查它属于哪个账号，同时也是**最快的凭证失效检测**：

```json
{ "source": "live", "id": "3xme", "name": "我自己", "avatar": "https://…" }
```

先问直播站（`POST /live_api/baseuser/userinfo`，不签名、只要会话），失败再问 www（`GET /rest/v/profile/get`，需要 sig4 与 www 票据）。两边都失败时会把两条原因一起报出来：

```json
{
  "error": "kuaishou: login required: live session rejected the cookie: 当前登录失效，请重新登录。\nkuaishou: login required: /rest/v/profile/get answered 109; the cookie carries no www session (kuaishou.server.webday7_st and _ph)"
}
```

出现 `当前登录失效` 就说明 Cookie 已经过期，之后所有需要登录的命令都会失败——先从浏览器重新复制再试，不要在过期 Cookie 上排查别的问题。

## 查询用户

```powershell
.\ks.exe userinfo -uid 'your_uid'
```

```json
{
  "name": "主播名称",
  "is_live": true
}
```

`is_live` 为 `true` 表示开播，`false` 表示明确未开播，`null` 表示未知。请求或业务解析失败时尽量保留部分 JSON，错误写到标准错误并返回非零退出码；**不要将失败理解为未开播**。

## 获取与选择直播流

```powershell
.\ks.exe fetch-stream-url -url 'https://live.kuaishou.com/u/your_uid'
.\ks.exe fetch-stream-url -url 'https://live.kuaishou.com/u/your_uid' -codec hevc -quality 2
.\ks.exe fetch-stream-url -url 'https://live.kuaishou.com/u/your_uid' -format hls
```

输出两部分：`web_stream_data` 含主播、状态、封面、全部 FLV 候选和 HLS 地址；`stream_data` 是本次选中的一条流。录制或播放地址取 `stream_data.record_url`。失败时增加 `error` 并保留可用的部分数据。

只要全部候选、不需要选择时，直接在 Go 中调用 `client.FetchLive(ctx, roomURL)`。有 Cookie 时默认先查用户状态，明确未开播就不请求页面；需要直接诊断页面可加 `-skip-user-info`，这不代表绕过登录或访问控制。

| 参数 | 默认值或说明 |
| --- | --- |
| `-url` | 必填，HTTPS 的 `live.kuaishou.com/u/<uid>` 或 `/profile/<uid>` |
| `-quality` | 数字枚举，默认 0 优先最高 bitrate；1 STANDARD、2 HIGH、3 SUPER、4 BLUE_RAY、5 UHD_4K |
| `-codec` | `auto`；优先 hevc，再 h264；h265 是 hevc 别名；显式编码缺规格时也会走备选 |
| `-format` | `flv` 或 `hls`；HLS 只接受自动编码和画质 0 |
| `-input` | 本地 HTML 或初始状态 JSON；指定后完全离线 |
| `-timeout` | `20s`；在线必须为正 |
| `-skip-user-info` | `false`；跳过 Cookie 用户预检查 |
| `-dump-dir` | 默认不保存；指定目录后保存已收到的实际 HTTP 响应 |

画质以 JSON 的 `qualityType` 为准，不按码率推测已有标签。先选择原编码和原画质；无匹配候选时，若指定了编码，先尝试自动编码下的同档位，再尝试自动编码和画质 0 的最高可用流。自动编码优先 hevc 再 h264，因此"最高"不是跨编码比较码率。不存在的明确编码（包括 `invalid`）按无匹配处理，而非参数错误。

画质 0 按编码偏好后：带标签候选的 `bitrate` 完整时取最高码率；码率不完整时依次用完整 `level`、全部已知标签排序取最高。相同码率保留首条来源，不被 `level` 或 `defaultSelect` 覆盖。只有候选完全无标签时才用旧规则：1→HD=1000，2→UHD=2000，3→BD=4000，0/4→OD 最高；5 无法认证为 4K，走备选流程，不伪造档位。全部超过阈值时选最低码率。完整规则见 [库 README](kuaishou/README.md#选择直播流)。

`stream_data.quality` 始终保留请求数字，`requested_codec` 是规范化的原请求编码（未指定为 `auto`）。`fallback` 始终输出布尔值，备选时为 `true` 并附英文 `fallback_reason`（不含流 URL）。实际规格看 `codec`、`quality_type` 和 `selected_stream.quality`。

缺规格且备选成功时正常退出，不加 `error`。非法画质、未知格式、HLS 限制、未知直播状态、无效 URL 或无法可靠排序仍报错，不通过回退隐藏。页面 `errorType` 存在且不为 `null` 时视为失败，错误只会带转义后的 `title`，不输出整份原始对象。

## 解析作品

```powershell
.\ks.exe work -url 'https://v.kuaishou.com/AbCdEf'
.\ks.exe work -url 'https://www.kuaishou.com/short-video/3xabc...'
.\ks.exe work -url 'https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk'
.\ks.exe work -url '3xabc...'
```

`-url` 接受这些输入，走同一条解析路径：

| 输入 | 示例 | 能解图集 |
| --- | --- | :--: |
| 直播站作品页 | `https://live.kuaishou.com/u/<eid>/<photoId>` | ✅ |
| 作品页 | `https://www.kuaishou.com/short-video/<photoId>` | ❌ |
| 网页分享页 | `https://www.kuaishou.com/fw/photo/<photoId>` | ❌ |
| 分享短链 | `https://v.kuaishou.com/<code>`（自动跟随，只跟快手指名域名、最多 5 跳） | ⚠️ 看跳转目标 |
| 整条分享文案 | `【快手】… https://v.kuaishou.com/xxxx 复制此链接…` | ⚠️ 看跳转目标 |
| 裸 photoId | `3xabc...` | ❌ |

**图集必须带作者 eid**，而只有三段链接里才有它。原因见下面「图集为什么要走两个接口」。

`https://live.kuaishou.com/u/<eid>` 是**直播间**不是作品，只有两段的链接会被拒绝；三段带 photoId 的才是作品。

```json
{
  "input": "https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk",
  "work_url": "https://www.kuaishou.com/short-video/3x5sis96ki85stk",
  "source": "live",
  "work": {
    "id": "3x5sis96ki85stk",
    "kind": "images",
    "caption": "",
    "author": { "id": "3xgqbnzwbmekmqm", "name": "憨憨2.0", "following": false, "living": false },
    "images": [{ "url": "https://…/0.webp", "width": 1080, "height": 1920 }],
    "music_name": "某首 BGM",
    "view_count": 15000,
    "like_count": 3086,
    "comment_count": 25,
    "created_at_ms": 1793154392128
  }
}
```

| 选项 | 说明 |
| --- | --- |
| `-dump-dir DIR` | 存原始载荷：`DIR/work-<photoId>.json`（www）或 `DIR/work-<photoId>-live.json`（直播站）。**解析失败时也会存** |
| `-type VALUE` | 手工试 GraphQL 的 `type` 变量，仅诊断用，正常不要传 |

输出字段的取舍：`kind` 按实际内容判定（`video` / `images`）；视频的 `streams` 带 `codec`（`h264` / `hevc`）并已去重；`can_comment` / `danmaku` 是 `*bool`，来源没说时是 `null` 而不是 `false`。字段来源对照见 [库 README](kuaishou/README.md#作品数据www)。

### 视频与图集走两个接口

`visionVideoDetail` 对**图集作品**返回 `status: 1040` 且所有字段为 null——它只服务视频。用 `-type atlas|2|image` 试过，三种都还是 1040，所以 `type` 不是区分项。

直播站的 `GET /live_api/profile/feedbyid?photoId=…` 能取图集，代价是字段更少、且用**直播站会话**。

所以顺序是：先 www（视频时信息最全），只有 www 明确回 `1040` 才落到直播站。对图集每次会多花一个请求，输出里的 `source` 会写明实际用了哪一路。

**直播站那个接口强制要求作者 eid。** 它把 `principalId` 与作品作者做匹配，缺失或不匹配都只回 `{"data":{"result":21}}`，不带任何作品数据。实测：

```
principalId = 作者本人 → 1750 字节，完整作品
principalId = 别人     → {"data":{"result":21}}
principalId 缺失       → {"data":{"result":21}}
```

所以**图集只能从 `/u/<eid>/<photoId>` 三段链接解析**。裸 photoId、`/short-video/<id>`、以及没落到三段链接的分享短链，都拿不到 eid，结果是 `ErrWorkAuthorRequired` 并提示改用完整链接。视频不受影响——www 本身就能服务视频，不需要 eid。

**已知缺口**：图集没有标题。直播站那侧的返回里没有 `caption` 字段，而 www 又不给图集。

## 列出作者作品

```powershell
.\ks.exe user-works -eid '3xp3pjmyvy4u2j2'
.\ks.exe user-works -eid '3xp3pjmyvy4u2j2' -limit 50
```

| 参数 | 说明 |
| --- | --- |
| `-eid` | 作者 eid，必填。可从作品链接取第二段（`/u/<eid>/<photoId>`） |
| `-limit` | 取够 N 条就停；`0`（默认）只取一页 |

输出 `eid`、`works`、`cursor`、`has_more`。

**需要 www 会话。** `/rest/v/profile/feed` 不是公开接口，缺少 `kuaishou.server.webday7_st` / `_ph` 时返回 `result:109`，命令会报 `login required` 并指出缺哪个 Cookie。直播站票据不能替代。

## 巨量 IP 代理池

本项目包含独立的 [`juliangip`](juliangip/README.md) SDK。CLI 默认不会产生付费提取；填好环境变量后显式加 `-juliangip`：

```powershell
.\ks.exe fetch-stream-url -url 'https://live.kuaishou.com/u/your_uid' -juliangip
.\ks.exe userinfo -uid 'your_uid' -juliangip
```

一次命令只提取一个 IP，随后构造固定代理的客户端，命令内所有请求共用同一个出口。代理提取与业务请求共享 `-timeout` 总截止时间。

`-juliangip` 优先于 `KUAISHOU_PROXY`，但不能与显式 `-proxy` 同时使用。未配置账密时走白名单模式并发送 `auto_white=1`；固定账密模式必须同时配置 `JULIANGIP_USERNAME` 和 `JULIANGIP_PASSWORD`。CLI 不输出代理地址、订单号、签名或账密。

SDK 使用 POST 表单避免把签名写进 URL，但 HTTP 仍会明文传输正文。若供应商接口只支持 HTTP，需显式设置 `JULIANGIP_ALLOW_INSECURE_HTTP=true`，这意味着接受签名和订单号可能被中间人看到。

代理只改变出口，平台仍可能按 Cookie、设备标识和调用频率限流。本工具不自动反复购买代理、不重试业务错误，也不会把"请求过快"当成未开播。

## 离线回放

```powershell
go run ./cmd/ks fetch-stream-url -url 'https://live.kuaishou.com/u/synthetic' -input .\kuaishou\testdata\multicodec.json -codec h265 -quality 5
go run ./cmd/ks fetch-stream-url -url 'https://live.kuaishou.com/u/synthetic' -input .\kuaishou\testdata\multicodec.json -format hls
```

输入上限 32 MiB，自动识别 HTML 或初始状态 JSON，支持开头 BOM 和裸 `undefined`，不执行 JS。`-url` 必填并用于身份校验；不发起请求、不加载 `.env`、忽略代理与超时。不要把 CLI 输出的整体 JSON 或 userinfo 响应当作初始状态输入。

## 响应与安全

```powershell
.\ks.exe userinfo -uid 'your_uid' -dump-dir .\responses
.\ks.exe fetch-stream-url -url 'https://live.kuaishou.com/u/your_uid' -dump-dir .\responses
.\ks.exe work -url '3xabc...' -dump-dir .\debug
```

`userinfo` / `fetch-stream-url` 每份生成唯一的 `response-*.body` 与 `response-*.json`（后者只记 URL、状态码、Content-Type，不存 Cookie 或完整头）。`work` 的 dump 是 `work-*.json`，写的是解析前的原始载荷。连接失败时不会生成虚假响应。

新目录/文件使用 `0700/0600`，Windows 上仍需限制 NTFS ACL。`.env`、`responses/`、`debug/` 已忽略；自定义目录需自行防止误提交。正文、用户资料和签名 URL 可能敏感，分享前必须脱敏。

默认验证 TLS，跨主机或降级 HTTP 的重定向不跟随；同主机最多请求 10 次，只保留最后响应。提取 URL 不代表已验证 CDN 可播放、地址时效性或播放器兼容性，本工具不是下载器。

Windows PowerShell 5.1 的文本重定向可能重新编码，不要用它代替 `-dump-dir`。管道解码前可设置 `[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)`，避免中文被系统代码页误解码。

## 更新记录

**2026-10**

| # | 改动 | 说明 |
| :--: | :-- | :-- |
| 1 | 真实签名 | 新增 [`sign`](sign/README.md) 包，纯 Go 复刻 sig4。原先发的是空签名 `__NS_hxfalcon=&caver=2` |
| 2 | 请求头纠正 | GET 不再带 `Origin`；区分 XHR 与文档导航；`kww` 只给 XHR |
| 3 | Chrome TLS 握手 | 默认用 `utls`，标准库指纹一眼可辨 |
| 4 | 限流与风控识别 | 令牌桶 + 退避；三类挑战返回可判别错误；风控与 429 不重试 |
| 5 | 凭证新鲜度 | 过期票据不再发送；`CookieHealth()` 暴露状态 |
| 6 | 作品数据 | 详情、评论、作者作品、搜索、推荐流；GraphQL query 原文由脚本逐字提取并带校验和 |
| 7 | 链接解析 | 六种输入形态，短链自动跟随；直播间链接被拒绝 |
| 8 | 图集支持 | www 拒服务图集时自动落到直播站单作品接口 |
| 9 | 账号反查 | 新增 `whoami` / `Client.WhoAmI`，直播站与 www 双路兜底，兼作凭证失效检测 |
| 10 | 批量取链接 | 新增 `Work.MediaURLs()` 与 `AllSearchWorks`，库侧把「枚举 → 取链接」串齐 |

依赖从「仅标准库」变为 `utls` + `brotli` + `zstd`，全部纯 Go、无 cgo。

## 验证

```powershell
go test ./... -count=1
go vet ./...
```

测试使用合成数据和本地 TLS 服务，不请求快手。真实 HTML 可通过 `KUAISHOU_TEST_PAGE` 文件路径和 `KUAISHOU_TEST_ROOM_URL` 对应 URL 显式启用，再执行 `go test ./kuaishou -run '^TestCapturedPage$' -count=1 -v`；未配置时跳过，真实响应不要加入夹具。

签名有一份独立对拍基准：`go test ./sign` 校验 14 条向量的**逐字节一致性**；`go test ./kuaishou -run TestQueryTextsAreUnchanged` 校验 GraphQL query 原文没有被手改。

## 已知限制

| 限制 | 原因 |
| --- | --- |
| 图集没有标题 | 直播站单作品接口的返回里没有 `caption`，www 又不服务图集 |
| 图集必须用三段链接 | 直播站接口把 `principalId` 与作者匹配，裸 photoId 拿不到 eid，只能报 `ErrWorkAuthorRequired` |
| `user-works` 需要 www 会话 | `/rest/v/profile/feed` 不是公开接口 |
| `kwscode`/`kwssectoken` 不能续期 | 它们由官方 JS 计算，纯 Go 需移植字节码虚拟机；本工具只能等过期后停发 |
| 不做自动过滑块 | 是"请求过密"的信号，硬过只会让下一次更快到来；且那套指纹与硬件绑定 |
| `whoami` 的成功形状未实测 | 实现时手上的 Cookie 已过期，只验证了「登录失效」分支；解析是宽松的，缺字段会明确报登录问题而不是返回半个账号 |
| 评论只在库层暴露 | `WorkComments` / `AllComments` 可用，CLI 不提供 |
| 不负责下载 | 只解析出链接（`Work.MediaURLs`），下载、去重、落盘由应用层做；也不验证 CDN 可播放性 |
