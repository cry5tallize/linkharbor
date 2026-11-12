# Douyin Go SDK

抖音 Web 只读 API 的纯 Go SDK。填入浏览器 Cookie，即可获取用户、作品、搜索与直播房间数据。

```text
Go 1.27+ · 纯 Go / 无 cgo · 只读
```

---

## 目录

- [简介](#overview)
- [特性](#features)
- [环境要求](#requirements)
- [安装](#install)
- [快速开始](#quick-start)
- [配置](#config)
- [Cookie 管理](#cookies)
- [API 参考](#api-reference)
- [Typed Struct](#typed-structs)
- [搜索](#search)
- [下载视频与图片](#downloads)
- [日志](#logging)
- [错误处理](#errors)
- [扩展点](#extensions)
- [动态 msToken](#mstoken)
- [设备指纹](#fingerprint)
- [并发与限速](#concurrency)
- [真实数据校验](#validation)
- [测试](#testing)
- [采集 CLI](#probe)
- [项目结构](#structure)
- [与 Python 版本的关系](#python)
- [已知限制](#limitations)
- [常见问题](#faq)
- [合规声明](#compliance)

---

<a id="overview"></a>
## 简介

`internal/platform/douyin` 收录自 [DouYin_Spider](https://github.com/cv-cat/DouYin_Spider) 的 Go 只读子集，作为 LinkHarbor 内部 SDK 封装抖音 Web 请求链路：

- **只读**：用户信息、作品列表、作品详情、综合/用户/直播搜索、自己的 uid/sec_uid。
- **Cookie only**：不需要扫码、验证码、ticket、ts_sign、dtrait。
- **纯 Go**：TLS 指纹由 [`bogdanfinn/tls-client`](https://github.com/bogdanfinn/tls-client) 提供；a_bogus、SECSDK 签名、mssdk strData 均为纯 Go 实现。
- **可对拍**：签名与 strData 有 Python 侧黄金向量；CLI 可采集真实 raw 并回放校对 typed struct。

> 本项目仅用于学习、研究及自有账号的数据访问。

---

<a id="features"></a>
## 特性

| 能力 | 说明 |
|---|---|
| Chrome TLS/HTTP2 指纹 | 使用 tls-client 的 Chrome profile，Header 顺序可控 |
| 浏览器 Cookie 线序 | 按 Chromium wire 顺序发送 Cookie |
| a_bogus | 纯 Go，按子域选择 `(aid, page_id)` |
| x-secsdk-web-signature | 纯 Go，覆盖 aweme detail/post 等受保护接口 |
| 动态 msToken | 默认走 mssdk `/web/r/token`，失败回退随机 token |
| webid | 自动换取并缓存，支持并发安全 |
| 动态 Cookie | 运行中整体替换/单条更新，无旧 cookie 残留 |
| Typed / Raw | 主接口返回 typed struct，同时保留原始 JSON |
| 搜索 | 综合搜索混合卡片、用户搜索、直播搜索 |
| 可观测 | 可注入 Logger、可读取状态码/logid/原始响应 |
| 可扩展 | HTTPClient、MSTokenProvider、Fingerprint、RawGet |

---

<a id="requirements"></a>
## 环境要求

| 项目 | 要求 |
|---|---|
| Go | 1.27+（由 `tls-client v1.18.1` 的 go directive 决定） |
| cgo | 不需要 |
| Node.js | 不需要 |
| Python | 不需要（仅生成黄金向量时需要） |
| 网络 | 需能访问 `www.douyin.com`、`mssdk.bytedance.com` |

---

<a id="install"></a>
## 安装

```bash
# 在 LinkHarbor 仓库内使用，依赖由根目录 go.mod 管理
```

---

<a id="quick-start"></a>
## 快速开始

```go
package main

import (
	"context"
	"fmt"
	"os"

	douyin "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

func main() {
	client, err := douyin.New(douyin.Config{
		Cookie: os.Getenv("DY_COOKIES"),
	})
	if err != nil {
		panic(err)
	}
	defer client.Close()

	ctx := context.Background()
	userURL := "https://www.douyin.com/user/MS4wLjABAAAA..."

	// 1. 用户主页
	profile, err := client.GetUserInfo(ctx, userURL)
	if err != nil {
		panic(err)
	}
	fmt.Println(profile.User.Nickname, profile.User.FollowerCount.Int64())

	// 2. 用户作品（单页 / 全量）
	page, err := client.GetUserWorks(ctx, userURL, "")
	if err != nil {
		panic(err)
	}
	fmt.Println(len(page.AwemeList), page.HasMore.Int64())

	works, err := client.GetUserAllWorks(ctx, userURL)
	if err != nil {
		panic(err)
	}
	for _, work := range works {
		fmt.Println(work.AwemeID, work.Desc)
	}

	// 3. 作品详情
	detail, err := client.GetWorkInfo(ctx, "https://www.douyin.com/video/7433523124836060416")
	if err != nil {
		panic(err)
	}
	fmt.Println(detail.AwemeDetail.Desc)

	// 4. 搜索
	general, err := client.SearchGeneral(ctx, "音乐", douyin.SearchGeneralOptions{})
	if err != nil {
		panic(err)
	}
	users, err := client.SearchUser(ctx, "音乐", douyin.SearchUserOptions{})
	if err != nil {
		panic(err)
	}
	lives, err := client.SearchLive(ctx, "音乐", douyin.SearchLiveOptions{})
	if err != nil {
		panic(err)
	}
	fmt.Println(len(general.Data), len(users.UserList), len(lives.Data))

	// 5. 自己的 uid / sec_uid
	uid, err := client.GetMyUID(ctx)
	if err != nil {
		panic(err)
	}
	secUID, err := client.GetMySecUID(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(uid, secUID)
}
```

运行示例：

```bash
cd internal/platform/douyin
DY_COOKIES='...' go run ./examples/basic https://www.douyin.com/user/MS4wLjABAAAA...
```

---

<a id="config"></a>
## 配置

```go
type Config struct {
	Cookie                string
	Proxy                 string
	Timeout               time.Duration
	Logger                Logger
	Profile               *profiles.ClientProfile
	Fingerprint           *Fingerprint
	HTTPClient            tls_client.HttpClient
	MSTokenProvider       MSTokenProvider
	DisableDynamicMSToken bool
	MSTokenURL            string
	OwnSecUID             string
	MaxPages              int
}
```

| 字段 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `Cookie` | `string` | 必填 | 完整浏览器 Cookie |
| `Proxy` | `string` | `""` | 代理 URL，如 `http://127.0.0.1:7890` |
| `Timeout` | `time.Duration` | `30s` | 单次请求超时 |
| `Logger` | `Logger` | `slog.Default()` | 日志实现 |
| `Profile` | `*profiles.ClientProfile` | `Chrome_154` | TLS 指纹 profile |
| `Fingerprint` | `*Fingerprint` | 捕获的 Chrome 档案 | 设备/浏览器字段覆盖 |
| `HTTPClient` | `tls_client.HttpClient` | 新建 | 注入自定义 transport |
| `MSTokenProvider` | `MSTokenProvider` | 内置 mssdk | 自定义 msToken 换取 |
| `DisableDynamicMSToken` | `bool` | `false` | 强制随机 msToken |
| `MSTokenURL` | `string` | mssdk 官方端点 | 测试/镜像 |
| `OwnSecUID` | `string` | `""` | 自己的 sec_uid，用于 `from_user_page=0` |
| `MaxPages` | `int` | `0` | 全量作品最大页数，0 = 不限 |

示例：

```go
client, err := douyin.New(douyin.Config{
	Cookie:  os.Getenv("DY_COOKIES"),
	Proxy:   "http://127.0.0.1:7890",
	Timeout: 45 * time.Second,
})
```

---

<a id="cookies"></a>
## Cookie 管理

### 获取 Cookie

1. 在已登录的 `www.douyin.com` 打开开发者工具；
2. 找一个 `/aweme/v1/web/` 请求；
3. 复制完整 `Cookie` 请求头。

建议包含：

- `sessionid`
- `UIFID`
- `s_v_web_id`
- `ttwid`

缺少 `UIFID` 时，作品详情、搜索等接口更容易被风控拦截。

### SDK 自动处理

- 按 Chromium wire 顺序重排已知 Cookie；
- 移除 Cookie 中的 `msToken`（真实请求只在 query 中携带）；
- 缺失 `s_v_web_id` 时生成格式合法的值；
- 补齐若干浏览器页面会写的 presence-only Cookie；
- 响应 `Set-Cookie` 会合并回 SDK 的 Cookie 映射。

### 动态切换

`Client` 是并发安全的，Cookie 可以运行中切换：

```go
// 整体替换：同时清理 webid / msToken 缓存
client.SetCookies("sessionid=...; UIFID=...; ttwid=...;")

// 单条更新：ttwid / sessionid / UIFID 变化时清理 msToken 缓存
client.SetCookie("sessionid", "...")

// 诊断查看；生产环境不要打日志
fmt.Println(client.CookieString())
```

底层 transport 不启用 cookie jar，Cookie 完全由 SDK 管理，因此不会出现旧 cookie 叠加到新 Cookie 头上的问题。

---

<a id="api-reference"></a>
## API 参考

### 用户与作品

| 方法 | 返回（error 省略） | 接口 |
|---|---|---|
| `GetUserInfo(ctx, userURL)` | `UserProfile` | `/aweme/v1/web/user/profile/other/` |
| `GetUserInfoRaw(ctx, userURL)` | `Response` | 同上 |
| `GetUserWorks(ctx, userURL, maxCursor)` | `UserWorksPage` | `/aweme/v1/web/aweme/post/` |
| `GetUserWorksRaw(ctx, userURL, maxCursor)` | `Response` | 同上 |
| `GetUserAllWorks(ctx, userURL)` | `[]Aweme` | 自动分页 |
| `GetUserAllWorksRaw(ctx, userURL)` | `[]json.RawMessage` | 自动分页，原始 JSON |
| `GetWorkInfo(ctx, workURL)` | `WorkDetail` | `/aweme/v1/web/aweme/detail/` |
| `GetWorkInfoRaw(ctx, workURL)` | `Response` | 同上 |

`maxCursor` 传空字符串等价于 `"0"`。

### 搜索

| 方法 | 返回（error 省略） | 接口 |
|---|---|---|
| `SearchGeneral(ctx, query, opts)` | `SearchGeneralResult` | `/aweme/v1/web/general/search/single/` |
| `SearchGeneralRaw(...)` | `Response` | 同上 |
| `SearchUser(ctx, query, opts)` | `SearchUserResult` | `/aweme/v1/web/discover/search/` |
| `SearchUserRaw(...)` | `Response` | 同上 |
| `SearchLive(ctx, query, opts)` | `SearchLiveResult` | `/aweme/v1/web/live/search/` |
| `SearchLiveRaw(...)` | `Response` | 同上 |

### 账号与设备

| 方法 | 返回（error 省略） | 说明 |
|---|---|---|
| `GetMyUID(ctx)` | `int64` | 当前账号数字 uid |
| `GetMyUIDRaw(ctx)` | `Response` | 原始 `query/user` 响应 |
| `GetMySecUID(ctx)` | `string` | creator user/info + `/user/self` 兜底 |
| `GetDeviceID(ctx)` / `WebID(ctx)` | `string` | 设备 webid |
| `SetOwnSecUID(secUID)` | — | 自己主页请求带 `from_user_page=0` |
| `SetMSToken(token)` | — | 手动固定 msToken |

### 客户端与原始请求

| 方法 | 说明 |
|---|---|
| `SetCookies(raw)` | 整体替换 Cookie |
| `SetCookie(name, value)` | 单条更新 |
| `CookieString()` | 当前 Cookie 头 |
| `Cookies()` | 当前 Cookie 映射的副本 |
| `Fingerprint()` | 当前设备档案 |
| `HTTPClient()` | 底层 tls-client |
| `RawGet(ctx, url, headers)` | 调用未封装接口，仍带 Cookie/风控识别/日志 |
| `Close()` | 释放连接 |

### Response

```go
type Response struct {
	StatusCode int
	Header     map[string][]string
	Raw        []byte
}

func (r Response) JSON(v any) error
func (r Response) String() string
func (r Response) HeaderGet(name string) string
func (r Response) HeaderValues(name string) []string
func (r Response) LogID() string
```

`Raw` 在风控错误时也可能非空，便于记录挑战页或空响应。

### 包级辅助函数

| 函数 | 说明 |
|---|---|
| `ParseAwemeID(url)` | 解析 `/video/`、`/note/`、`/slides/`、`modal_id` |
| `SecUserIDFromURL(url)` | 从用户主页 URL 取 sec_user_id |
| `SecSDKSign(url, ts, uifid)` | 计算 x-secsdk-web-signature |
| `SignURL(url, ts, uifid)` | 返回带签名的完整 URL |
| `BuildMSTokenPlaintext(opts, fp)` | mssdk strData 明文 |
| `BuildMSTokenReport(opts, fp)` | mssdk 完整请求体 |
| `RandomMSToken()` | 随机 107 字符 token |
| `IsProtected(path)` / `ProtectedPaths` | SECSDK 保护路径 |

---

<a id="typed-structs"></a>
## Typed Struct

主接口返回 typed struct；需要完整 JSON 时使用对应的 `...Raw` 方法。

> Client 的顶层返回值是**值类型**（`UserProfile`、`UserWorksPage`、`WorkDetail`、`Search*`、`Response`），拿到后可直接使用。结构体内部的可选嵌套对象仍使用指针（如 `*User`、`*Aweme`、`*Video`）来表达“存在/不存在”；Go 的 GC 会管理这些指针，不存在悬垂引用。

### Flex 类型

抖音同一字段可能返回数字、字符串或 `null`，因此使用：

| 类型 | 接受 | 常用方法 |
|---|---|---|
| `FlexString` | string / number / null | `String()` |
| `FlexInt64` | number / numeric string / null | `Int64()` |
| `FlexFloat64` | number / numeric string / null | `Float64()` |
| `FlexBool` | bool / 1/0 / "true" / "false" | `Bool()` |

### 主要结构

| 类型 | 说明 |
|---|---|
| `UserProfile` | 用户主页响应，核心是 `User *User` |
| `User` | 昵称、签名、头像、关注/粉丝/获赞/作品数、IP 属地、直播状态等 |
| `UserWorksPage` | 作品分页，`AwemeList []Aweme` |
| `WorkDetail` | 作品详情，核心是 `AwemeDetail *Aweme` |
| `Aweme` | 视频/图文作品 |
| `Statistics` | 点赞、评论、收藏、分享、推荐、播放 |
| `Video` | `play_addr`、`play_addr_265`、`play_addr_h264`、`bit_rate`、封面等 |
| `Image` | 普通图片/封面：`uri`、`url_list`、宽高、文件大小 |
| `AwemeImage` | 图集图片：`download_url_list`、`clip_type`、`live_photo_type`、`resolution_log_param`、live-photo `video` |
| `ImageResolutionLogParam` | 图集分辨率元数据 |
| `ImageAlbumMusicInfo` / `ImageComment` | 图集背景音乐 / 评论提示 |
| `Music` | 音乐 id / id_str、标题、作者、封面、播放地址 |
| `TextExtra` | 话题、@、caption 区间 |
| `VideoTag` | `tag_id`、`tag_name`、`level` |
| `BitRate` | 码率、gear、分辨率、play_addr |
| `LiveRoom` / `LiveOwner` | 直播搜索 `lives.rawdata` 解析结果 |

完整字段见 [`types.go`](./types.go)。

### 示例

```go
profile, _ := client.GetUserInfo(ctx, userURL)
fmt.Println(
	profile.User.Nickname,
	profile.User.FollowerCount.Int64(),
	profile.User.IPLocation,
)

work := detail.AwemeDetail
fmt.Println(work.AwemeID, work.Desc, work.Statistics.DiggCount.Int64())
fmt.Println(work.Video.PlayAddr.URLList[0])

for _, tag := range work.VideoTag {
	fmt.Println(tag.TagName)
}

// 图集作品（aweme_type=68）
if work.AwemeType.Int64() == 68 {
	for _, img := range work.Images {
		fmt.Println(img.URLList[0], img.DownloadURLList[0])
		fmt.Println(img.ClipType.Int64(), img.LivePhotoType.Int64())
		if img.Video != nil && img.Video.PlayAddr != nil {
			fmt.Println("live photo:", img.Video.PlayAddr.URLList[0])
		}
	}
}
```

### Raw

```go
resp, err := client.GetWorkInfoRaw(ctx, workURL)
if err != nil {
	// resp 仍可能非空
}
var payload map[string]any
_ = resp.JSON(&payload)
```

---

<a id="search"></a>
## 搜索

### 综合搜索

```go
result, err := client.SearchGeneral(ctx, "音乐", douyin.SearchGeneralOptions{
	SortType:       "0", // 0 综合, 1 最多点赞, 2 最新发布
	PublishTime:    "0", // 0 不限, 1 一天内, 7 一周内, 180 半年内
	FilterDuration: "",  // "", 0-1, 1-5, 5-10000
	SearchRange:    "0", // 0 不限, 1 最近看过, 2 还未看过, 3 关注的人
	ContentType:    "0", // 0 不限, 1 视频, 2 图文
	Offset:         "0",
	Count:          "15",
})
```

`data` 是混合卡片，按 `Type` / `CardUniqueName` 区分：

| `type` | `card_unique_name` | 可用字段 |
|---|---|---|
| `1` | `video` | `AwemeInfo *Aweme` |
| `4` | `user` | `UserList []SearchUserItem` |
| `6` | `related_word` | `RelatedWordList`、`CardInfo` |
| `22` | `aladdin_music` | `Music *SearchMusicCard` |
| 其他 | 任意 | `CommonAladdin`、`Data`、`LiveInfo` 等 `json.RawMessage` |

```go
for _, item := range result.Data {
	switch {
	case item.AwemeInfo != nil:
		fmt.Println("video", item.AwemeInfo.AwemeID)
	case len(item.UserList) > 0:
		fmt.Println("user", item.UserList[0].UserInfo.Nickname)
	case len(item.RelatedWordList) > 0:
		fmt.Println("related", item.RelatedWordList[0].RelatedWord)
	case item.Music != nil:
		fmt.Println("music chart", item.Music.Title)
	}
}
```

音乐榜单卡片：

```go
card := item.Music // *SearchMusicCard
for _, group := range card.MusicList {
	fmt.Println(group.Name, len(group.Music), len(group.MusicIDs))
}
```

### 用户搜索

```go
users, err := client.SearchUser(ctx, "音乐", douyin.SearchUserOptions{
	Fans:     "", // 0_1k / 1k_1w / 1w_10w / 10w_100w / 100w_
	UserType: "", // common_user / enterprise_user / personal_user
})
for _, item := range users.UserList {
	fmt.Println(item.UserInfo.Nickname, item.UserInfo.FollowerCount.Int64())
}
```

### 直播搜索

```go
lives, err := client.SearchLive(ctx, "音乐", douyin.SearchLiveOptions{})
for _, item := range lives.Data {
	room, err := item.Lives.ParseLiveRoom()
	if err != nil {
		continue
	}
	fmt.Println(room.Title, room.UserCount.Int64(), room.Owner.Nickname)
	fmt.Println(room.Cover.URLList[0])
}
```

`SearchLiveItem.Lives` 是 aweme 形状；完整房间 JSON 在 `Lives.RawData`，`ParseLiveRoom()` 会解析成 `LiveRoom`。

### Raw

```go
resp, err := client.SearchGeneralRaw(ctx, "音乐", douyin.SearchGeneralOptions{})
```

---

<a id="downloads"></a>
## 下载视频与图片

SDK 只负责获取元数据，不直接下载 CDN 文件。所有可下载地址都在 typed struct 里。

### 地址字段

| 资源 | 字段 | 说明 |
|---|---|---|
| 视频播放地址 | `Video.PlayAddr.URLList` | 最常用 |
| H264 / H265 | `Video.PlayAddrH264` / `PlayAddr265` | 按编码选择 |
| 视频下载地址 | `Video.DownloadAddr.URLList` | 可能是带后缀/水印的下载版 |
| 分档视频 | `Video.BitRate[i].PlayAddr.URLList` | 按 `GearName` / 码率选择 |
| 视频封面 | `Video.Cover` / `OriginCover` / `DynamicCover` | 图片 |
| 图集展示图 | `AwemeImage.URLList` | 普通图片 CDN |
| 图集下载图 | `AwemeImage.DownloadURLList` | 下载版，可能带水印 |
| live photo | `AwemeImage.Video.PlayAddr.URLList` | 首图常见 |
| 用户头像 | `User.AvatarThumb` / `AvatarMedium` / `AvatarLarger` | 图片 |
| 用户封面 | `User.CoverURL` | 图片 |
| 直播封面 | `LiveRoom.Cover.URLList` | 图片 |
| 直播流 | `LiveRoom.StreamURL` | 原始 JSON，需解析 |

### 必需 Header（重点）

CDN URL 本身已经带签名，**通常不需要 Cookie**。视频 CDN 对 `Referer` 很敏感：

| Header | 建议值 | 说明 |
|---|---|---|
| `Referer` | `https://www.douyin.com/` | `douyinvod.com` 视频 CDN 缺失会 403（Python 项目 2026-09-27 实测） |
| `User-Agent` | 与 SDK 指纹一致 | 推荐 `client.Fingerprint().UA` |
| `Accept` | `*/*` | 可选 |
| `Accept-Language` | `zh-CN,zh;q=0.9` | 可选 |
| `Range` | `bytes=0-` | 可选，断点/流式下载 |

补充：

- 图片 CDN（`douyinpic.com`）实测不校验 Referer，但建议统一带上。
- 直播流建议 `Referer: https://live.douyin.com/`、`Origin: https://live.douyin.com` 和相同 UA。
- 不建议默认带 Cookie：签名 URL 已包含授权，带 Cookie 只会扩大泄漏面；若某些 CDN 仍 403，再按抓包补充。
- 不要修改 URL 里的 `x-expires`、`x-signature`、`l` 等参数；它们是签名的一部分。

### Go 下载示例

```go
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	douyin "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

// CDN 可能 302 到另一个域名；保留原始 Referer，避免重定向后 403。
var downloadClient = &http.Client{
	Timeout: 5 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		// 保留首次请求的 Referer，避免 302 后被改成 CDN 域名。
		if len(via) > 0 {
			req.Header.Set("Referer", via[0].Header.Get("Referer"))
		}
		return nil
	},
}

func download(ctx context.Context, rawURL, dst, referer string) error {
	if referer == "" {
		referer = "https://www.douyin.com/"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Referer", referer)
	req.Header.Set("User-Agent", douyin.DefaultFingerprint().UA)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")

	resp, err := downloadClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusForbidden {
			return fmt.Errorf("403: 检查 Referer、URL 是否过期、是否保留了完整 query")
		}
		return fmt.Errorf("unexpected HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, resp.Body)
	return err
}
```

使用：

```go
detail, err := client.GetWorkInfo(ctx, workURL)
if err != nil {
	panic(err)
}
aweme := detail.AwemeDetail

// 图集
if len(aweme.Images) > 0 {
	for i, img := range aweme.Images {
		url := firstURL(img.DownloadURLList, img.URLList)
		if url == "" {
			continue
		}
		name := fmt.Sprintf("image_%02d.jpg", i)
		if err := download(ctx, url, name, "https://www.douyin.com/"); err != nil {
			fmt.Println("download", name, err)
		}
		if img.Video != nil && img.Video.PlayAddr != nil {
			liveURL := firstURL(img.Video.PlayAddr.URLList)
			_ = download(ctx, liveURL, fmt.Sprintf("image_%02d_live.mp4", i), "https://www.douyin.com/")
		}
	}
	return
}

// 视频
if aweme.Video != nil {
	url := firstURL(aweme.Video.PlayAddr.URLList)
	if err := download(ctx, url, "video.mp4", "https://www.douyin.com/"); err != nil {
		fmt.Println("download video", err)
	}
}
```

`firstURL` 辅助函数：

```go
func firstURL(lists ...[]string) string {
	for _, list := range lists {
		for _, u := range list {
			if u != "" {
				return u
			}
		}
	}
	return ""
}
```

### 视频清晰度

```go
for _, br := range aweme.Video.BitRate {
	fmt.Println(br.GearName, br.BitRate.Int64(), br.PlayAddr.URLList[0])
}
```

- `PlayAddr` 是播放地址；
- `DownloadAddr` 是下载版，可能带后缀 logo；
- `DownloadSuffixLogoAddr` 明确是带 logo 版本；
- `PlayAddrH264` / `PlayAddr265` 按编码选择。

### 直播流

`LiveRoom.StreamURL` 是原始 JSON，常见结构：

```json
{
  "default_resolution": "FULL_HD1",
  "resolution_name": {"FULL_HD1": "蓝光", "SD1": "标清"},
  "flv_pull_url": {"FULL_HD1": "...", "SD1": "..."},
  "hls_pull_url": "...",
  "hls_pull_url_map": {"FULL_HD1": "...", "SD1": "..."},
  "rtmp_pull_url": "..."
}
```

解析示例：

```go
room, err := item.Lives.ParseLiveRoom()
if err != nil {
	return
}

var stream struct {
	DefaultResolution string            `json:"default_resolution"`
	FLVPullURL        map[string]string `json:"flv_pull_url"`
	HLSPullURL        string            `json:"hls_pull_url"`
	HLSPullURLMap     map[string]string `json:"hls_pull_url_map"`
}
if err := json.Unmarshal(room.StreamURL, &stream); err != nil {
	return
}

fmt.Println(stream.DefaultResolution)
fmt.Println(stream.FLVPullURL[stream.DefaultResolution])
fmt.Println(stream.HLSPullURL)

// 直播流使用 live.douyin.com 作为 Referer
liveURL := stream.FLVPullURL[stream.DefaultResolution]
if liveURL == "" {
	liveURL = stream.HLSPullURL
}
_ = download(ctx, liveURL, "live.flv", "https://live.douyin.com/")
```

直播流建议：

- `Referer: https://live.douyin.com/`
- `Origin: https://live.douyin.com`
- 与 SDK 一致的 `User-Agent`
- `flv_pull_url` 是 FLV 流，适合边下边存；
- `hls_pull_url` / `hls_pull_url_map` 是 m3u8 播放列表，需要用 HLS 客户端或分片下载，不能直接当 mp4；
- `rtmp_pull_url` 需要 RTMP 客户端；
- FLV/HLS/RTMP 地址同样是签名 URL，会过期，需要重新请求搜索或房间信息。

### 403 排查清单

1. **视频没带 `Referer`**：这是 `douyinvod.com` 最常见原因。
2. **URL 过期**：`x-expires` 已过，重新调用 `GetWorkInfo` / `GetUserWorks` 获取新地址。
3. **query 被截断**：不要把 `?` 后面的签名参数去掉或重排。
4. **用错字段**：封面、头像、视频地址不要混用。
5. **多 CDN 域名**：`URLList` 有多个地址，失败时换下一个。
6. **地区/IP 限制**：部分资源与请求 IP 绑定。
7. **直播流**：先确认用的是 `flv_pull_url` / `hls_pull_url`，而不是封面。

`curl` 快速验证：

```bash
curl -L \
  -H 'Referer: https://www.douyin.com/' \
  -H 'User-Agent: Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36' \
  -o video.mp4 \
  'https://v26-web.douyinvod.com/...'
```

> 图片 CDN 用普通 `net/http` 即可；视频 CDN 的关键是 `Referer`，不需要复刻 API 的 TLS 指纹。

<a id="logging"></a>
## 日志

默认使用 `log/slog`：

```go
import "log/slog"

handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
	Level: slog.LevelDebug,
})
client, err := douyin.New(douyin.Config{
	Cookie: os.Getenv("DY_COOKIES"),
	Logger: douyin.NewSlogLogger(slog.New(handler)),
})
```

接口与 `tls-client` 一致：

```go
type Logger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
	Warn(format string, args ...any)
	Error(format string, args ...any)
}
```

不输出日志：

```go
Logger: douyin.NewNoopLogger()
```

SDK 默认只记录请求路径和状态码，不记录 Cookie、msToken 或完整签名 URL。

---

<a id="errors"></a>
## 错误处理

风控拒绝通常返回 HTTP 200 + 空 body / 挑战页，SDK 会返回 `*douyin.RiskError`：

```go
var risk *douyin.RiskError
if errors.As(err, &risk) {
	fmt.Println(risk.Kind)       // 见下表
	fmt.Println(risk.Message)
	fmt.Println(risk.StatusCode)
	fmt.Println(risk.LogID)
}
```

| `Kind` | 含义 | 常见原因 |
|---|---|---|
| `bdturing` | 触发人机验证 | IP、频率、签名不一致 |
| `passport_verify` | 需要二次身份验证 | 缺少 dtrait、账号风控 |
| `empty` | HTTP 200 空响应 | 签名参数错误或被拦截 |
| `challenge` | acrawler 挑战页 | 需要 `__ac_signature` |
| `non_json` | 非 JSON 响应 | 页面跳转、接口变更 |

哨兵错误：

```go
errors.Is(err, douyin.ErrEmptyCookie)
errors.Is(err, douyin.ErrEmptyResponse)
errors.Is(err, douyin.ErrNonJSON)
```

网络错误直接返回底层 `tls-client` 错误；超时由 `context` 或 `Config.Timeout` 控制。

---

<a id="extensions"></a>
## 扩展点

| 扩展点 | 用途 |
|---|---|
| `Config.Logger` | 注入日志实现 |
| `Config.HTTPClient` | 注入自定义 `tls-client`（测试/连接复用） |
| `Config.Profile` | 切换 TLS profile |
| `Config.Fingerprint` | 覆盖 UA、屏幕、CPU、内存、WebGL |
| `Config.MSTokenProvider` | 自定义 msToken 换取 |
| `Config.DisableDynamicMSToken` | 关闭内置 mssdk 换取 |
| `Config.MSTokenURL` | 覆盖 mssdk 端点 |
| `Config.OwnSecUID` / `SetOwnSecUID` | 自己主页 `from_user_page=0` |
| `Client.RawGet` | 调用未封装接口 |
| `Client.SetCookies` / `SetCookie` | 运行时切换 Cookie |
| `Client.Search*` | 综合/用户/直播搜索 |
| `Aweme.ParseLiveRoom` | 解析直播 `rawdata` |
| `douyin.ProtectedPaths` | 扩展 SECSDK 保护路径 |
| `douyin.NewABogusSigner(...)` | 自定义 a_bogus 时间/随机序列/UA/geo |
| `BuildMSTokenPlaintext` / `BuildMSTokenReport` | 自定义 strData 传输/对拍 |

### 自定义 msToken

```go
type MSTokenProvider interface {
	Token(ctx context.Context) (string, error)
}

type MyProvider struct{}

func (MyProvider) Token(ctx context.Context) (string, error) {
	return "your-token", nil
}

client, err := douyin.New(douyin.Config{
	Cookie:          os.Getenv("DY_COOKIES"),
	MSTokenProvider: MyProvider{},
})
```

### 自定义 Fingerprint

```go
fp := douyin.DefaultFingerprint()
fp.ScreenWidth = "1920"
fp.ScreenHeight = "1080"
fp.CPUCoreNum = "8"
fp.DeviceMemory = "16"

client, err := douyin.New(douyin.Config{
	Cookie:      os.Getenv("DY_COOKIES"),
	Fingerprint: &fp,
})
```

也兼容 Python 项目的 `DY_FP_*` 环境变量：

```bash
export DY_FP_SCREEN_WIDTH=1920
export DY_FP_SCREEN_HEIGHT=1080
export DY_FP_CPU_CORE_NUM=8
```

---

<a id="mstoken"></a>
## 动态 msToken

默认走完整的 mssdk `/web/r/token` 链路：

1. `go:embed` 加载 `profiles/mstoken_profile.json`；
2. 用有序 JSON 树合并 UA / 屏幕 / CPU / WebGL / audio 等动态字段，保持 key 顺序；
3. `custom` 以嵌套 JSON 字符串写入，`ms_version` 移到末尾；
4. 标准 RC4 + 自定义 base64 生成 `strData`；
5. 组装 `{"magic":538969122,"version":1,"dataType":8,"strData":...,"tspFromClient":...,"ulr":0}`；
6. POST 到 `mssdk.bytedance.com/web/r/token?ms_appid=6383`；
7. 从 `x-ms-token` 响应头或 `Set-Cookie` 取 token；
8. 缓存 10 分钟，失败回退随机 107 字符 token。

控制方式：

```go
// 完全离线：使用随机 token
client, err := douyin.New(douyin.Config{
	Cookie:                os.Getenv("DY_COOKIES"),
	DisableDynamicMSToken: true,
})

// 手动固定
client.SetMSToken("...")

// 自定义链路
client, err = douyin.New(douyin.Config{
	Cookie:          os.Getenv("DY_COOKIES"),
	MSTokenProvider: myProvider{},
})
```

`BuildMSTokenPlaintext` / `BuildMSTokenReport` 对外导出，便于做字节级对拍或自定义传输。

> `profiles/mstoken_profile.json` 是 `../utils/mstoken_profile.json` 的副本。Python 侧更新设备档案后需要同步复制。

---

<a id="fingerprint"></a>
## 设备指纹

默认档案来自 Python 项目抓取的 Chrome 环境：

| 字段 | 默认值 |
|---|---|
| UA / `sec-ch-ua` | Chrome 155 |
| 屏幕 | 2560×1440 |
| CPU 核数 | 20 |
| 内存 | 32 |
| WebGL | NVIDIA GeForce RTX 5060 Ti |
| 语言 | `zh-CN,zh;q=0.9,en;q=0.8,zh-TW;q=0.7,ja;q=0.6` |

建议 Cookie、指纹和 TLS profile 来自同一台机器。

---

<a id="concurrency"></a>
## 并发与限速

- `Client` 本身并发安全：Cookie、webid、msToken、签名计数器都有锁保护。
- SDK **不做内置限速**，并发/重试/退避由业务侧控制。
- 推荐用 `context`、`errgroup`、信号量或 worker pool 控制并发。
- 批量分页时注意 `Config.MaxPages` 和 `ctx` 取消。
- 高并发前建议先用 `cmd/douyin-probe` 测一轮风控表现。

---

<a id="validation"></a>
## 真实数据校验

以下结果来自 2026-11-12 的实际探测（单个账号，仅代表当时接口形态）：

| 能力 | 结果 |
|---|---|
| 用户信息 | 200，字段完整 |
| 用户作品 | 200，3 页 57 条 |
| 作品详情（视频） | 200，3 个视频作品 |
| 作品详情（图集） | 200，`aweme_type=68`、`media_type=42`、6 张图 |
| 综合搜索 | 200，2 个关键词各 15 条 |
| 用户搜索 | 200，2 个关键词各 25 条 |
| 直播搜索 | 200，5 / 12 个房间 |
| 整轮请求 | 14 个（13 + 图集 1），0 错误 |

`cmd/douyin-probe -replay` 重新解码：

```text
run-search: 12 raw files, 0 missing fields, 0 errors
run-image:   1 raw file,  0 missing fields, 0 errors
```

校验过程中修正过的真实差异包括：

- `video_tag` 从 `[]string` 修正为 `[]VideoTag`
- 新增 `media_type`、`duration`、`recommend_count`
- 新增 `play_addr_265` / `play_addr_h264` / `bit_rate` / `download_addr`
- 新增 `music.id_str`
- 新增 `text_extra.caption_start` / `caption_end`
- 新增 `user.cover_url` / `avatar_168x168`
- 搜索新增视频/用户/相关词/音乐卡片
- 直播新增 `lives.rawdata` → `LiveRoom`
- 图集：`Images` 从 `[]Image` 改为 `[]AwemeImage`
- 图集：新增 `download_url_list` / `clip_type` / `live_photo_type` / `resolution_log_param`
- 图集：新增 `image_album_music_info` / `image_comment` / `image_crop_ctrl`
- 图集：live-photo 首图带 `video`，并补齐 `is_bytevc1` / `play_addr_lowbr`

---

<a id="testing"></a>
## 测试

```bash
cd internal/platform/douyin

go build ./...
go vet ./...
go test ./...
go test -race ./...
```

覆盖：

- SM3 标准向量
- a_bogus（固定时间、随机序列、counter）
- `x-secsdk-web-signature`
- mssdk strData 明文 / 完整请求体（与 Python SHA256 + 长度一致）
- mssdk 动态换取（本地 TLS 服务端模拟 `x-ms-token` / `Set-Cookie`）
- 动态 Cookie（整体替换/单条更新无残留）
- typed struct 解码与 Flex 类型
- 搜索 typed 解码（视频/用户/相关词/音乐卡片、直播房间）
- query 规范化、Cookie wire 顺序、Params 更新位置

真实网络冒烟（可选）：

```bash
DY_COOKIES='...' DY_TEST_USER_URL='https://www.douyin.com/user/MS4w...' \
  go test -run TestLive -v
```

---

<a id="probe"></a>
## 采集 CLI

`cmd/douyin-probe` 用于采集真实 raw、记录错误、回放校对 typed struct。

```bash
cd internal/platform/douyin

# 读取 .env，按 targets.go / targets.json 请求
go run ./cmd/douyin-probe -dir ..

# 显式指定
go run ./cmd/douyin-probe \
  -env cmd/douyin-probe/.env \
  -targets ../targets.json \
  -out ./probe_out/run-1

# 不发新请求，用当前 struct 重新解码
go run ./cmd/douyin-probe -replay ./probe_out/run-1
```

输出：

```text
probe_out/<run-id>/
├── index.jsonl
├── summary.json
├── raw/
├── headers/
├── typed/
└── typed-replay/
```

详细说明见 [`cmd/douyin-probe/README.md`](./cmd/douyin-probe/README.md)。

---

<a id="structure"></a>
## 项目结构

```text
internal/platform/douyin/
├── client.go              # Client / Config / HTTP / Cookie / 风控识别
├── api_user.go            # 用户、作品
├── api_me.go              # uid / sec_uid / webid
├── api_search.go          # 综合/用户/直播搜索
├── types.go               # typed struct、Flex 类型、LiveRoom
├── abogus.go              # a_bogus
├── sm3.go                 # SM3
├── secsdk.go              # x-secsdk-web-signature
├── mstoken.go             # msToken provider 接口
├── mstoken_dynamic.go     # mssdk strData / token 换取
├── orderedjson.go         # 保序 JSON
├── cookie.go              # 有序 Cookie
├── params.go              # query 构造
├── headers.go             # header 构造
├── fingerprint.go         # 设备档案
├── logger.go              # Logger
├── response.go            # Response / header 读取
├── errors.go              # RiskError / 哨兵错误
├── profiles/
│   └── mstoken_profile.json
├── cmd/douyin-probe/      # 真实响应采集 CLI
├── examples/basic/        # 最小示例
└── *_test.go
```

---

<a id="python"></a>
## 与 Python 版本的关系

只读子集不涉及：

- `bd-ticket-guard`
- `x-tt-session-dtrait`
- ticket / ts_sign / private_key
- protobuf / WebSocket
- 创作者上传
- 评论/点赞/收藏等写接口

因此不需要：

```text
DY_TICKET
DY_TS_SIGN
DY_CLIENT_CERT
DY_PRIVATE_KEY
DY_DTRAIT_BLOB
```

只需要：

```text
DY_COOKIES
```

---

<a id="limitations"></a>
## 已知限制

1. **只读**：不包含登录、发布、私信、直播弹幕、评论/点赞。
2. **搜索卡片类型动态**：目前实测 `type=1/4/6/22`，其他关键词可能出现新卡片；未知字段在 raw 中保留。
3. **接口会变**：签名与字段基线有日期，抖音改版后需要更新。
4. **Cookie 与设备需匹配**：建议 Cookie、`DY_FP_*`、TLS profile 同源。
5. **无内置限速/重试**：由业务侧控制。
6. **`UIFID` 很重要**：缺失时高风控接口容易空响应。

图集 `images[]` 已用真实数据校验一次；不同图集仍可能有额外字段，raw 中会保留。

---

<a id="faq"></a>
## 常见问题

### 返回空响应 / `RiskError.Kind == "empty"`

- 检查 Cookie 是否登录态、是否包含 `UIFID`；
- 降低频率或换 IP；
- 用 `-no-dynamic-mstoken` 对比随机 token 与动态 token；
- 用 `-debug` 查看请求路径和状态。

### `passport_verify`

只读接口通常不需要 dtrait；如果出现，优先检查 Cookie/设备是否与指纹一致。

### mssdk 换取失败

SDK 会自动回退随机 token。若日志频繁 warning：

- 检查 `mssdk.bytedance.com` 是否可达；
- 检查 `profiles/mstoken_profile.json` 是否与当前设备档案同步；
- 尝试 `MSTokenProvider` 自定义。

### 搜索结果里没有视频

综合搜索是混合卡片。先看 `item.Type` / `item.CardUniqueName`，再取 `AwemeInfo`、`UserList`、`Music` 或 `RelatedWordList`。

### 直播搜索的 `Lives` 里没有房间标题

房间详情在 `Lives.RawData`，调用 `Lives.ParseLiveRoom()`。

### 切换账号后数据还是旧的

使用 `SetCookies()` 整体替换；它会清理 `webid`/`msToken` 缓存。

---

<a id="compliance"></a>
## 合规声明

本项目仅用于学习、研究及自有账号的数据访问。使用前请确认符合抖音的服务条款和当地法律法规。请勿用于批量骚扰、数据倒卖、发布违法内容或其他侵害他人权益的场景。
