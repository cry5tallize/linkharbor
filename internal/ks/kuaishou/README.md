# 快手直播 Go 库

日常使用只需要三个入口：**查用户、获取全部流、选择一条流**。不需要自己请求接口、解析 HTML 或处理中间状态。

Go 1.22+，导入路径 `github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou`。依赖 `utls`、`brotli`、`zstd`，全部纯 Go、无 cgo；签名部分见 [`sign`](../sign/README.md)。本仓库只使用它的库接口，没有内置命令行工具。

## 三个主要入口

| 调用 | 返回 | 用途 |
| --- | --- | --- |
| `client.GetUserInfo(ctx, uid)` | `*UserInfo, error` | 查询用户名称和是否开播，不获取直播流 |
| `client.FetchLive(ctx, roomURL)` | `*LiveInfo, error` | 一次调用返回主播、状态、封面、全部 FLV 候选和 HLS 地址 |
| `kuaishou.SelectStream(info, options)` | `*StreamData, error` | 按编码和画质选一条流，不再请求网络 |

另外只有两个准备/辅助入口：`NewClient(config)` 创建客户端，`ParseLive(body, roomURL)` 离线解析 HTML 或初始状态 JSON。URL 校验、用户响应解码和页面结构处理均为内部实现，不需要关注。

## 快速使用

以下是完整的在线示例。环境变量由调用方读取，库不会自动加载 `.env`：

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "time"

    "github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
)

func main() {
    client, err := kuaishou.NewClient(kuaishou.Config{
        Cookie: os.Getenv("KUAISHOU_COOKIE"),
    })
    if err != nil {
        log.Fatal(err)
    }
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()

    info, err := client.FetchLive(ctx, "https://live.kuaishou.com/u/your_uid")
    if err != nil {
        log.Printf("fetch failed: %v", err)
        return
    }
    if !*info.IsLive {
        fmt.Println("offline")
        return
    }

    fmt.Printf("anchor=%s, FLV candidates=%d, HLS=%t\n",
        info.AnchorName, len(info.FLVURLList), info.M3U8URL != "")

    stream, err := kuaishou.SelectStream(info, kuaishou.SelectionOptions{
        Quality: kuaishou.QualityHigh,
        Codec:   "auto",
    })
    if err != nil {
        log.Printf("selection failed: %v", err)
        return
    }
    if stream.Fallback {
        fmt.Println(stream.FallbackReason)
    }
    fmt.Println(stream.RecordURL)
}
```

`your_uid` 需换成实际用户 ID。完整播放地址可能含临时凭据，不要公开真实输出。

## 账号反查

`client.WhoAmI(ctx)` 用当前 Cookie 反查它属于哪个账号，也是最快的凭证失效检测：

```go
me, err := client.WhoAmI(ctx)
if errors.Is(err, kuaishou.ErrLoginRequired) {
    // Cookie 过期或缺票据；err 里会写明是哪一路、缺什么
}
fmt.Println(me.Source, me.ID, me.Name) // live / www
```

两路来源，按顺序尝试：

| 方法 | 端点 | 签名 | 需要 |
| --- | --- | --- | :-- |
| `LiveMe(ctx)` | `POST /live_api/baseuser/userinfo`（空 body） | 无 | 直播站会话 |
| `Profile(ctx)` | `GET /rest/v/profile/get` | sig4 | www 会话 |

`WhoAmI` 先走直播站（便宜且只需会话），它报 `ErrLoginRequired` 再走 www，两边都失败时返回两条原因的合并错误。

失效的识别靠直播站返回的 `data.kshellBalance.result == 6001`，其 `error_msg`（例如 `当前登录失效，请重新登录。`）会原样带进错误里。

`Me` 的字段：`Source`、`ID`、`Name`、`Avatar`；www 那一路另给 `EID` 与 `UserID`。

## 查用户与全部流

只需要用户信息时，使用 `client.GetUserInfo(ctx, "your_uid")`。成功返回的 `UserInfo` 包含 `Name` 和 `IsLive`，无需额外调用解析函数。

需要直播流时，直接调用 `FetchLive`，**不必先手动调用 `GetUserInfo`**。它会在有 Cookie 时自动预检查：明确未开播就直接返回；确认开播后请求页面。无 Cookie 时直接获取页面。预检查失败会返回错误，不擅自绕过。

`FetchLive` 是一次库调用，不保证只发送一次 HTTP 请求，也不逐条访问 CDN。

| `LiveInfo` 字段 | 含义 |
| --- | --- |
| `AnchorName`、`LiveURL`、`Poster` | 主播名称、规范房间 URL、直播封面 |
| `IsLive` | `*bool`：`true` 开播，`false` 明确未开播，`nil` 无法确定 |
| `FLVURLList` | 全部有效编码、档位和来源的候选列表，不限于选中编码 |
| `M3U8URL` | 页面提供的独立 HLS 地址，没有分档或编码保证 |
| `Warnings` | 个别分支或候选无效，但其他数据可能仍可使用 |
| `Responses` | 诊断用原始响应，不参与 JSON 序列化 |

每个 FLV 候选 `Variant` 都带 `URL`，保留原始 `Bitrate`、`QualityType`、`Name`、`ShortName`、`Level` 和 `ID` 等元数据；`Codec` 会归一化大小写及别名，例如 h265 转为 hevc。已识别的 `qualityType` 映射为数字 `Quality`，未知或缺失标签时 `Quality=nil`，不猜测、不丢弃原始标签。无需选择即可遍历 `FLVURLList`，加上 `M3U8URL` 就是当前页面提取到的全部可接受播放地址。

**先检查 `err`，再使用状态。** `GetUserInfo`、`FetchLive` 和 `ParseLive` 失败时保留部分结果；`IsLive=nil` 不能当成未开播。用户原始响应在 `UserInfo.Response`，不会随 JSON 输出。明确未开播时不返回旧流地址。

页面 `errorType` 存在且不为 `null` 时仍返回错误；若其中 `title` 是字符串，错误会使用带引号的转义形式（Go `fmt` 的 `%q`）附上标题，不输出完整原始对象。缺规格的选流回退不适用于页面或请求错误。

## 选择直播流

统一使用 `SelectStream(info, SelectionOptions{...})`，用户只传数字枚举，不再传 OD/HD 或另一份 `QualityType`。空选项表示 `QualityAuto=0`、自动编码、FLV 格式。

| 数字 | Go 常量 | 匹配 JSON 的 `qualityType` | 此次样本的名称 |
| --- | --- | --- | --- |
| 0 | `QualityAuto` | 在当前候选中自动选最高，不是平台标签 | 不固定 |
| 1 | `QualityStandard` | `STANDARD` | 高清 |
| 2 | `QualityHigh` | `HIGH` | 超清 |
| 3 | `QualitySuper` | `SUPER` | 蓝光 4M |
| 4 | `QualityBlueRay` | `BLUE_RAY` | 蓝光 质臻 |
| 5 | `QualityUHD4K` | `UHD_4K` | 4K |

枚举固定，与平台 `id`、`level` 和数组下标无关。名称来自 JSON，表中只是样本展示，不是硬编码的展示名或码率承诺。例如请求 1 匹配的是 `STANDARD`，不能因名称写着“高清”而改选标签 `HIGH`。`4K` 是展示名称，不是 `UHD_4K` 标签的别名。

| 常用选项 | 效果 |
| --- | --- |
| `SelectionOptions{}` | 自动选编码，优先 HEVC，无匹配 HEVC 才选 H.264；优先最高 bitrate |
| `SelectionOptions{Quality: 1}` | 优先选择 STANDARD，缺档时选择备选最高 |
| `SelectionOptions{Codec: "hevc", Quality: QualityHigh}` | 优先 HEVC 的 HIGH，缺规格时按下述顺序选择备选 |
| `SelectionOptions{Codec: "h264", Quality: QualityUHD4K}` | 优先 H.264 的 UHD_4K，即数字 5，缺规格时选择备选 |
| `SelectionOptions{Format: "hls"}` | 选择独立 HLS 地址 |

外部包使用常量时需加 `kuaishou.` 前缀；接收一个普通整数变量时使用 `kuaishou.Quality(value)` 转换，选择函数仍校验范围 0 到 5。

**缺规格时选择备选：** `SelectStream` 首先严格选择原编码和原画质。仅无匹配候选，或无标签而不能证明请求的 4K 时，才按以下顺序继续：

1. 若原请求指定了编码，改为自动编码，保持原画质，优先尝试其他编码的同档位。
2. 仍无匹配时，改为自动编码和 `QualityAuto`，按 hevc、h264 等编码偏好选择最高可用流。

不存在的明确编码字符串（包括 `invalid`）同样按无匹配处理，会触发备选。无任何可用备选仍返回错误。非法画质枚举、未知格式、HLS 限制、未知直播状态、坏 URL、不可靠排序等错误不触发回退；某一步遇到这些错误时立即返回，不继续尝试掩盖错误。

**平台数据优先：**

- 请求 1 到 5 时按标签精确匹配，不受码率变化影响，同档位多来源选第一条。匹配忽略大小写和首尾空白，但输出原始标签不变。
- 自动编码在匹配的候选中优先 `hevc`，无匹配 HEVC 才选 `h264`，然后是未提供编码、其他编码的字典序。`h265` 等同 `hevc`，`avc` 等同 `h264`。具体档位先精确匹配标签再选编码，例如只有 H.264 提供 4K，请求 5 的自动编码会直接选 H.264；显式 HEVC 则回退到 H.264 的 4K，并说明原因。
- 请求 0 时，先按上述编码偏好选编码，再选最高，即使 H.264 码率更高也优先匹配的 HEVC。当前编码的带标签候选全有 `Bitrate` 就按最高码率，回退 H.264 时同理；码率不完整仍保留原元数据兜底，全有 `Level` 就按最高等级，否则标签全已识别才按枚举顺序取最高。无法可靠判断时返回错误。并列保持首条来源，相同码率不被 `level` 或 `defaultSelect` 覆盖。
- 有标签却缺少请求档位时走上述备选流程，不把码率猜成缺失标签。标签部分缺失或出现未知标签也不能触发旧规则；自动画质只在带标签候选中选，无标签候选仍保留在完整列表。未知标签有可靠码率或等级时仍可参与最高选择，否则返回排序错误。
- HLS 没有可靠分档元数据，仅允许 `QualityAuto=0` 和自动编码。不会因 FLV 存在 4K 就把 HLS 宣称为 4K。

**无标签才兜底：** 显式编码只检查该编码的候选，自动编码检查全部候选。只有这个范围内完全没有非空 `qualityType`，才使用旧规则的对应部分：

| 请求枚举 | 内部旧规则 | 行为 |
| --- | --- | --- |
| 0、4 | OD | 最高码率 |
| 1 | HD | 不超过 1000 的最高码率 |
| 2 | UHD | 不超过 2000 的最高码率 |
| 3 | BD | 不超过 4000 的最高码率 |
| 5 | 无可靠对应 | 触发备选流程，不能凭码率认证 4K |

阈值不做单位换算，全都超过阈值时选最低码率。无码率但有完整等级时只允许 0/4 取最高；码率混合缺失时报错。既无码率也无等级时保留旧反向索引：0/4/3 取末项，2 取倒数第二项，1 取倒数第三项，不足时取首项。旧 SD/LD 没有这份平台枚举的对应档位，不再作为用户可选值，也不新增虚构的平台标签。

结果地址取 `StreamData.RecordURL`。`Quality` 是原请求的数字（Auto 也输出 0），不会改成备选画质；`RequestedCodec` / `requested_codec` 始终输出规范化的原请求编码，未指定为 `auto`。`Fallback` / `fallback` 始终输出布尔值，严格选择成功为 `false`；选择备选成功为 `true`，并用英文 `FallbackReason` / `fallback_reason` 说明请求编码和画质，不包含流 URL，无回退时省略原因。

`SelectionMode` 仍为 `platform` 或 `legacy`；实际规格看 `Codec`、`QualityType` 和 `SelectedStream.Quality`。例如请求 4 或 5，最终选择 HIGH 时，顶层 `Quality` 仍为 4 或 5，`SelectedStream.Quality` 为 2。无标签的 4K 请求可以得到 legacy 最高流，但实际标签和数字仍为空，不会认证为 4K。HLS/未开播不输出 FLV 选流字段，但仍有 `requested_codec` 和 `fallback`。候选排序不影响原列表，提取成功也不代表 CDN 已验证可播放。

## 作品数据（www）

除直播外，`Client` 还能拉 `www.kuaishou.com` 的作品数据。它和直播共用同一个 Cookie、同一个传输层、同一个限流器；两个站点各持一个签名器，因为引擎版本号不同。

| 方法 | 端点 | 签名 | 返回 |
| --- | --- | :--: | --- |
| `FetchWork(ctx, WorkRef)` | 先 www 详情，被拒后落到直播站 | 视来源 | `*Work` |
| `FetchWorkWithRaw(ctx, WorkRef)` | 同一获取与回退流程，保留所选响应 | 视来源 | `WorkResult` |
| `WorkDetail(ctx, photoID)` | GraphQL `visionVideoDetail` | 无 | `*Work` |
| `LiveWorkRaw` / `ParseLiveWork` | `GET /live_api/profile/feedbyid` | sig4 | `[]byte` / `*Work` |
| `WorkDetailRaw` / `ParseWorkDetail` | 同上，拆成取与解两步 | 无 | `json.RawMessage` / `*Work` |
| `WorkComments(ctx, photoID, cursor)` | GraphQL `commentListQuery` | 无 | `*CommentPage` |
| `AllComments(ctx, photoID, limit)` | 同上，自动翻页 | 无 | `[]Comment` |
| `UserWorks(ctx, eid, cursor)` | `POST /rest/v/profile/feed` | sig4 | `*WorkPage` |
| `AllUserWorks(ctx, eid, limit)` | 同上，自动翻页 | sig4 | `[]Work` |
| `SearchWorks(ctx, keyword, cursor, sessionID)` | `POST /rest/v/search/feed` | sig4 | `*WorkPage` |
| `HotFeed(ctx, cursor)` | `POST /rest/v/feed/hot` | sig4 | `*WorkPage` |

两个来源的取舍：www 详情有 manifest、码率、标题；直播站单作品接口字段少、没有标题，但**能取图集**。`FetchWork` 先 www，任何"这个接口没有内容"的失败（包括 1040 与需登录）都会落到直播站；风控与取消不会——换端点帮不上忙。

需要保存快照时使用 `FetchWorkWithRaw`：`Work` 与 `Raw` 来自同一次成功解码，www 的 raw 为 GraphQL data 对象，直播站为完整响应，两者均保留原字节。`FallbackCause` 单独记录触发回退的 www 错误；返回的 error 只表示最后一次失败，方便准确分类。原 `FetchWork` 仍在两次请求都失败时通过 `errors.Join` 保留两个错误。

直播站接口把 `principalId` 与作品作者匹配，缺失或不匹配只回 `{"data":{"result":21}}`。所以 `WorkRef.EID` 必须等于作品作者才能解图集，而只有 `/u/<eid>/<photoId>` 三段链接携带它；否则返回 `ErrWorkAuthorRequired`。视频不需要 eid。

`Work` 的字段按来源填充，缺的就是那一侧没有：

| 字段 | 来源 | 说明 |
| --- | --- | --- |
| `kind` | 推导 | `video` / `images`，按实际拿到的内容判定 |
| `images` | 直播站 | `[{url,width,height}]`，只有图集有 |
| `streams` | www | 多编码多码率，带 `codec`（`h264` / `hevc`），重复 URL 已去重 |
| `tags` | www | 话题标签，带原始 `type` |
| `music_name` | 直播站 | BGM 名；www 的查询没有这个字段 |
| `can_comment` / `danmaku` | www | `*bool`，来源没说时是 `null`，不是 `false` |
| `risk_tag` | www | 平台风险提示，正常为空 |
| `width` / `height` | 直播站 | 作品尺寸 |
| `author.following` / `author.living` | 两路都有 | 关注状态、是否在播 |

**刻意没有建模的**：`expTag`、`llsid`（内部追踪）、`useVideoPlayer`（与 `kind` 重复）、`onlyFollowerCanComment`（语义是"仅粉丝可评论"，和 `canAddComment` 不是一回事，硬合并会误导）、`videoFeature` / `audioFeature` / `kvqScore`（画质评估，与本项目目的无关）。

```go
work, err := client.WorkDetail(ctx, "3xabc...")
fmt.Println(work.Caption, work.Author.Name, int64(work.LikeCount))

works, err := client.AllUserWorks(ctx, "3xau...", 50)
```

`Work` 同时承载视频和图集：`VideoURL` + `Streams` 是视频，`Images` 是图集，`Work.URL` 是可直接打开的页面地址。

`Count` 同时接受数字和 `"74万"` 这类缩写串。同名字段在两个端点上形状不同，转换集中在类型里，调用方不用判断。

### 输入解析

`ParseWorkInput(input)` 不联网，从页面链接、分享文案、无协议头的链接或裸 photoId 里取出 photoId。认得的页面形态：

| 形态 | 示例 |
| --- | --- |
| 作品页 | `https://www.kuaishou.com/short-video/<photoId>` |
| 直播站作品页 | `https://live.kuaishou.com/u/<eid>/<photoId>` |
| 网页分享页 | `https://www.kuaishou.com/fw/photo/<photoId>` |
| 分享短链 | `https://v.kuaishou.com/<code>`（留待解析） |

eid 和 photoId 外形一样，只能靠位置区分：`/u/<eid>` 是直播间（两段，拒绝），`/u/<eid>/<photoId>` 才是作品（三段）。

`ResolveWorkInput(ctx, input)` 在它之上多一步：分享短链（`v.kuaishou.com`、`/f/`）会跟随跳转取回 id。

跟随跳转只允许快手指名域名、最多 5 跳，与客户端本身的跨站限制一致。短链页面若直接渲染了作品链接而不做跳转，也会从正文里取。

### 查询文本是生成的，不要手改

GraphQL 的 query 文本由服务端做持久化查询匹配，差一个字符就被拒。这两段原文由脚本从原始项目逐字提取：

```powershell
python kuaishou/testdata/genqueries.py
go test ./kuaishou -run TestQueryTextsAreUnchanged
```

`gqlQueryDigests` 会拦住手改：改了常量却忘了重新生成，测试直接失败。

### 两个请求形状的坑

- **搜索翻页换 body**：首屏是 `keyword/page/webPageArea/pcursor`，后续页换成 `keyword/pcursor/searchSessionId`。混用会改变请求画像。
- **推荐流首屏是零长度 body**，翻页发字面量 `{}`。所以 `requestSpec` 用 `sendBody` 区分「没有 body」和「空 JSON 对象」。

### 已知差距

Cookie 的字段顺序尚未按浏览器的 path 作用域合同逐个复刻。原始项目对同一站点维护了二十多套顺序，这里目前按粘贴进来的原样发送。功能可用，但长时间高频请求时，这一层会比签名更早暴露问题。

## 配置与离线解析

| `Config` 字段 | 默认值与用途 |
| --- | --- |
| `Cookie` | 空；传入有权使用的单行 Cookie |
| `ProxyAddr` | 空；显式 HTTP/HTTPS 代理，无协议时补 `http://`；空值仍可能使用标准库环境代理 |
| `Timeout` | `0` 使用默认 20 秒，负数拒绝；每次 HTTP 请求的超时 |
| `SkipUserInfo` | `false`；仅需直接探测页面时设为 `true`，页面请求仍携带 Cookie |

需要给两次网络请求共享截止时间时，使用同一个 `context.WithTimeout`。它不能中断已经开始的本地解析。支持 `https://live.kuaishou.com/u/<uid>` 和 `/profile/<uid>`，不展开短链；默认验证 TLS，拒绝跨主机或降级 HTTP 的重定向。

离线时不创建客户端，直接 `ParseLive(body, roomURL)`。它自动区分 HTML 和初始状态 JSON，支持开头的 UTF-8 BOM 和数据值位置的裸 `undefined`，不执行 JavaScript。输入上限 32 MiB；房间 URL 仍用于校验身份，不会被请求。

使用现有 CLI 回放合成数据，以下命令在 `go/` 目录执行：

```powershell
go run ./cmd/ks fetch-stream-url -url 'https://live.kuaishou.com/u/synthetic' -input .\kuaishou\testdata\multicodec.json -codec h265 -quality 5
go test ./... -count=1
go vet ./...
```

## 限流、风控与凭证

这些都在 `Config` 上。默认值保持原先的宽松行为，但线上建议显式收紧。

| `Config` 字段 | 默认值与用途 |
| --- | --- |
| `RequestsPerSecond` | `0` 不限速。**这是被滑块拦住的首要原因**，建议从 `1` 或更低开始 |
| `Burst` | `0` 等同 `1`；令牌桶深度 |
| `MaxRetries` | `0` 不重试；只对网络错误和 5xx 重试，风控与 429 永不重试 |
| `RetryBaseDelay` | `0` 等同 `500ms`；指数退避起点，带抖动 |
| `CookieSource` | 空；替代 `Cookie` 的逐请求凭证来源，用于动态续期 |
| `Transport` | 空；注入自定义 `http.RoundTripper` |
| `Profile` | 零值即 `ChromeProfile()`；浏览器身份与请求头形态 |
| `KeepStaleTickets` | `false`；见下 |
| `DisableSigning` | `false`；仅供离线诊断 |

### 签名

`/live_api/*` 中命中白名单的接口会自动带上真实 `__NS_hxfalcon`（配 `caver=2`）。
签名由 [`sign`](../sign/README.md) 纯 Go 实现，逐字节对齐浏览器引擎；每次重试都会重新签名，
因为令牌里带调用计数和时间戳，重放旧令牌本身就是可识别特征。

未命中白名单的接口不签名：多带一个参数会改变请求画像。

### 凭证新鲜度

`kwscode` / `kwssectoken` 只有 6 分钟寿命。真浏览器到点会**删掉**、再由页面 SDK 重签；
而把一份静态 Cookie 反复发送，几分钟后就变成了「真浏览器不会发出的过期票据」。

默认行为是过期后不再发送这对票据，`Client.CookieHealth()` 报告状态，便于界面提示：

```go
health := client.CookieHealth()
if health.TicketsExpired {
    // 提示用户重新授权，或由 CookieSource 换一份新凭证
}
```

要保留发送过期票据的旧行为，设 `Config.KeepStaleTickets = true`；但那正是要避免的信号。

### 风控与限流的应答

```go
_, err := client.FetchLive(ctx, roomURL)
switch {
case kuaishou.IsRiskControl(err):
    // 需要人工过一次滑块，不要立刻重试
case kuaishou.IsRateLimited(err):
    // 显式限流，退避
}
```

### TLS 指纹

标准库的握手指纹一眼可辨，请求声称 Chrome 却在握手阶段就被否定。所以 `NewClient`
**默认**就使用 `ChromeTransport`，不需要额外开关：

```go
client, err := kuaishou.NewClient(kuaishou.Config{
    Cookie:            os.Getenv("KUAISHOU_COOKIE"),
    ProxyAddr:         os.Getenv("KUAISHOU_PROXY"),
    RequestsPerSecond: 1,
})
```

只模拟 TLS 层，不模拟 HTTP/2 帧；ALPN 默认 `http/1.1`，因为直播站对浏览器和非浏览器
客户端都协商 HTTP/1.1。需要自定义 ALPN 时直接用 `ChromeTransport(proxy, "h2", "http/1.1")`
并自己保证能说该协议。

需要退回标准库握手（例如代理会终止 TLS）时：

```go
transport, err := kuaishou.StdTransport(os.Getenv("KUAISHOU_PROXY"))
if err != nil {
    log.Fatal(err)
}
client, err := kuaishou.NewClient(kuaishou.Config{Transport: transport})
```

## 旧调用迁移

这次是 API 精简重构，没有保留重复的旧函数包装。

| 旧调用 | 新调用 |
| --- | --- |
| `GetUserInfo` 返回正文，再 `ParseUserInfo` | `GetUserInfo` 直接返回 `UserInfo`，`Living` 改为三态 `IsLive` |
| `FetchWebStreamData(ctx, url, check)` | `FetchLive(ctx, url)`，跳过检查用 `Config.SkipUserInfo` |
| `FetchStreamURL(info, quality)` | `SelectStream(info, SelectionOptions{Quality: 数字枚举})` |
| `FetchStreamURLWithOptions(info, options)` | `SelectStream(info, options)` |
| `ParseWebStreamData` / `ParseInitialState` | `ParseLive` 自动识别输入 |
| 手动 `NormalizeRoomURL` | 获取或解析时内部处理 |

画质接口已改为数字：`SelectionOptions.Quality` 使用 `Quality` 类型，删除输入 `QualityType`；CLI 使用 `-quality 0..5`，不再接受旧字符串或 `-quality-type`。旧数字索引含义不再适用，例如 1 现在是 STANDARD，不是 UHD。输出的 `quality` 也改为数字，原始标签仍在 `quality_type`。

`userinfo` 输出用户名称和三态开播状态的 JSON。需要实际服务端正文时使用 `-dump-dir`。

动态代理池没有耦合进本包。其他项目可先通过 [`juliangip`](../juliangip/README.md) SDK 的 `Acquire` 获取一个标准代理 URL，再传入 `Config.ProxyAddr`。这样代理供应商逻辑和快手解析保持独立；一次 `FetchLive` 使用同一个 `Client`，用户预检查和页面请求自然固定为同一代理。
