# douyin-probe

用于**采集真实响应、记录错误、校对 typed struct** 的命令行工具。

```text
读取 .env → 批量请求 → 保存 raw/headers/typed → 回放校对 types.go
```

---

## 目录

- [它解决什么问题](#why)
- [工作流程](#workflow)
- [快速开始](#quick-start)
- [配置 .env](#env)
- [配置目标](#targets)
- [运行参数](#flags)
- [输出结构](#output)
- [index.jsonl 字段](#index)
- [Replay：不发新请求校对字段](#replay)
- [修正 Typed Struct 的流程](#calibrate)
- [常见问题](#faq)
- [安全注意](#security)

---

<a id="why"></a>
## 它解决什么问题

抖音接口返回的 JSON 字段多、类型不稳定（数字/字符串/null 混用），直接凭文档或猜测写 struct 很容易出现：

- 字段名拼错；
- 把对象数组写成 `[]string`；
- 数字字段实际返回字符串；
- 新卡片类型没有对应字段；
- 风控时返回空 body，错误信息丢失。

`douyin-probe` 把每个请求的原始响应、响应头、错误和 typed 解码结果全部落盘，方便逐项对照修正。

---

<a id="workflow"></a>
## 工作流程

1. 从 `.env` 读取 `DY_COOKIES`；
2. 读取 `targets.go` 常量或 `targets.json`；
3. 依次请求：
   - 当前账号 uid / sec_uid（可选）
   - 作者主页
   - 作者作品分页
   - 作品详情
   - 搜索（general / user / live）
4. 每个请求记录状态码、logid、耗时、错误、风险类型、raw、headers、typed；
5. 单个请求失败不会中断整批；
6. 用 `-replay` 对已保存 raw 重新解码，快速迭代 `types.go`。

---

<a id="quick-start"></a>
## 快速开始

在 `go-sdk/` 目录下：

```bash
# 1. 配置 .env（可放在仓库根目录，或 cmd/douyin-probe/.env）
printf "DY_COOKIES='...'\n" > ../.env

# 2. 配置目标（二选一）
#    a) 编辑 cmd/douyin-probe/targets.go
#    b) 使用 targets.json
cp cmd/douyin-probe/targets.example.json ../targets.json

# 3. 运行
go run ./cmd/douyin-probe -dir ..

# 4. 回放校对
go run ./cmd/douyin-probe -replay ./probe_out/<run-id>
```

---

<a id="env"></a>
## 配置 .env

只需要：

```bash
DY_COOKIES='完整浏览器 Cookie'
```

查找顺序：

1. `-env` 显式路径；
2. `<dir>/.env`；
3. `<dir>/../.env`；
4. `<dir>/../../.env`。

CLI 使用 `godotenv.Overload`，文件中的值会覆盖同名环境变量。

推荐直接从已登录的 `www.douyin.com` 复制完整 Cookie，并确认包含 `UIFID`。

---

<a id="targets"></a>
## 配置目标

有两种方式，二选一。

### 方式 A：Go 常量

编辑 [`targets.go`](./targets.go)：

```go
var UserURLs = []string{
	"https://www.douyin.com/user/MS4wLjABAAAA...",
}

var WorkURLs = []string{
	"https://www.douyin.com/video/7433523124836060416",
}

var SearchQueries = []string{"街头音要", "音乐"}
var SearchTypes = []string{"general", "user", "live"}

var CheckMyIdentity = true
```

### 方式 B：targets.json

```bash
cp cmd/douyin-probe/targets.example.json ../targets.json
```

```json
{
  "user_urls": [
    "https://www.douyin.com/user/MS4wLjABAAAA..."
  ],
  "work_urls": [
    "https://www.douyin.com/video/7433523124836060416"
  ],
  "search_queries": ["街头音要", "音乐"],
  "search_types": ["general", "user", "live"],
  "check_my_identity": true
}
```

`targets.json` 已在仓库 `.gitignore` 中，适合放真实账号 URL。

### 目标类型

| 配置 | 产生的请求 | kind |
|---|---|---|
| `UserURLs` | 用户主页 + 作品分页 | `user_info`、`user_works` |
| `WorkURLs` | 作品详情 | `work_info` |
| `SearchQueries` × `SearchTypes` | 综合/用户/直播搜索 | `search_general`、`search_user`、`search_live` |
| `CheckMyIdentity` | 当前账号 uid/sec_uid | `my_uid`、`my_sec_uid` |

搜索类型可选：

| 类型 | 接口 |
|---|---|
| `general` | `/aweme/v1/web/general/search/single/` |
| `user` | `/aweme/v1/web/discover/search/` |
| `live` | `/aweme/v1/web/live/search/` |

---

<a id="flags"></a>
## 运行参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `-dir` | `.` | `.env` / `targets.json` / 默认输出目录 |
| `-env` | `""` | 显式 `.env` 路径 |
| `-targets` | `""` | 显式 `targets.json` 路径 |
| `-out` | `""` | 显式输出目录；默认 `<dir>/probe_out/<run-id>` |
| `-pages` | `0` | 每个用户最多作品页数，0 = 全部 |
| `-timeout` | `60s` | 单次请求超时 |
| `-no-dynamic-mstoken` | `false` | 关闭 mssdk 动态 msToken，改用随机 token |
| `-debug` | `false` | 打开 SDK debug 日志 |
| `-replay` | `""` | 不发新请求，重新解码已有 probe 输出目录 |

示例：

```bash
# 全量目标
go run ./cmd/douyin-probe -dir ..

# 只抓前 3 页作品
go run ./cmd/douyin-probe -dir .. -pages 3

# 排查 msToken / 风控
go run ./cmd/douyin-probe -dir .. -no-dynamic-mstoken -debug

# 显式指定
go run ./cmd/douyin-probe \
  -env cmd/douyin-probe/.env \
  -targets ../targets.json \
  -out ./probe_out/manual-run
```

---

<a id="output"></a>
## 输出结构

```text
probe_out/<run-id>/
├── index.jsonl          # 每个请求一行
├── summary.json         # 总数 / 错误数 / 按 kind、status 统计
├── raw/                 # 原始响应体（JSON 或 HTML/txt）
├── headers/             # 完整响应头
├── typed/               # 当前 typed struct 解码后重新序列化
└── typed-replay/        # -replay 生成的解码结果
```

- `raw/` 文件名包含 `kind`、可读 ID 和短哈希，避免冲突。
- 空 body 不写 raw 文件，`index.jsonl` 中 `raw_bytes` 为 `0`。
- 风控错误的 raw 仍会保存，便于查看挑战页。
- `typed/` 会尽可能解码；`typed_missing` 标出关键字段缺失。

---

<a id="index"></a>
## index.jsonl 字段

```json
{
  "run_id": "20261112-153000",
  "time": "2026-11-12T07:30:00.123Z",
  "kind": "search_general",
  "input": "music",
  "api_path": "/aweme/v1/web/general/search/single/",
  "page": 1,
  "duration_ms": 421,
  "status_code": 200,
  "log_id": "20261112153000...",
  "raw_bytes": 1560016,
  "raw_sha256": "...",
  "raw_file": "raw/search_general_music_ab12cd34.json",
  "headers_file": "headers/search_general_music_ab12cd34.json",
  "typed_type": "SearchGeneralResult",
  "typed_file": "typed/search_general_music_ab12cd34.json",
  "typed_missing": "",
  "error": "",
  "risk": null
}
```

| 字段 | 说明 |
|---|---|
| `kind` | 请求类型 |
| `input` | URL 或搜索关键词 |
| `api_path` | 接口路径 |
| `page` | 作品分页页码 |
| `duration_ms` | 请求耗时 |
| `status_code` | HTTP 状态码 |
| `log_id` | `X-Tt-Logid` |
| `raw_bytes` / `raw_sha256` | 原始响应长度 / 哈希 |
| `raw_file` / `headers_file` / `typed_file` | 相对路径 |
| `typed_type` | 期望的 typed struct |
| `typed_missing` | 关键字段缺失，如 `user`、`aweme_detail`、`data` |
| `typed_error` | typed 解码错误 |
| `error` | 请求错误 |
| `risk` | 风控结构化信息 |

`risk` 示例：

```json
{
  "kind": "bdturing",
  "message": "触发人机验证（bdturing ...）",
  "status_code": 200,
  "log_id": "..."
}
```

---

<a id="replay"></a>
## Replay：不发新请求校对字段

修改 `types.go` 后，不需要重新抓包：

```bash
go run ./cmd/douyin-probe -replay ./probe_out/run-search
```

它会：

1. 读取 `index.jsonl`；
2. 对每个有 `raw_file` 的条目重新 `json.Unmarshal`；
3. 写入 `typed-replay/`；
4. 输出每个条目的摘要和缺失字段；
5. 最后打印 `N raw files, M missing fields, K errors`。

示例：

```text
[search_user] 音乐 missing="" users=25 has_more=1 first="网易云音乐"
[search_live] 音乐 missing="" items=12 has_more=1 first_room="24小时音乐在线听..."
replay: 12 raw files, 0 missing fields, 0 errors
```

`-replay` 不需要 `.env` 和 `targets.json`。

---

<a id="calibrate"></a>
## 修正 Typed Struct 的流程

### 1. 找字段

打开 `raw/<kind>_*.json`，确认：

- 字段名；
- 值是对象、数组、数字、字符串还是 null；
- 数组元素是对象还是标量。

### 2. 对照 typed

打开 `typed/` 或 `typed-replay/` 里的对应文件：

- 字段是否丢失；
- 数字是否被解析为 0；
- 对象数组是否报错；
- `typed_missing` 是否提示关键字段。

### 3. 修改 `types.go`

优先使用：

- `FlexString`：ID、可能为数字或字符串；
- `FlexInt64`：计数、可能为字符串；
- `FlexFloat64`：时长、倍率；
- `FlexBool`：`true/false`、`1/0`。

对象数组要定义明确类型，例如真实数据里的 `video_tag`：

```json
[{"tag_id":2025,"tag_name":"剧情演绎","level":1}]
```

应写成：

```go
type VideoTag struct {
	TagID   FlexInt64 `json:"tag_id"`
	TagName string    `json:"tag_name"`
	Level   FlexInt64 `json:"level"`
}
```

而不是 `[]string`。

### 图集作品（`aweme_type=68`）

图集和视频的字段不同，重点看：

- 顶层：`aweme_type=68`、`media_type=42`、`duration=0`
- `images[]`：`url_list`、`download_url_list`、`width`、`height`、`clip_type`、`live_photo_type`、`resolution_log_param`
- 首张图可能带 `video`（live photo）
- 作品层：`image_album_music_info`、`image_comment`、`image_crop_ctrl`

Go 侧对应：

- `Aweme.Images []AwemeImage`
- `AwemeImage.DownloadURLList`
- `AwemeImage.ResolutionLogParam`
- `AwemeImage.Video`
- `Aweme.ImageAlbumMusicInfo` / `ImageComment` / `ImageCropCtrl`

### 4. 重新 replay

```bash
go run ./cmd/douyin-probe -replay ./probe_out/run-search
```

直到 `0 missing fields, 0 errors`。

### 5. 补回归测试

在 `go-sdk/*_test.go` 或 `types_test.go` 中加最小 JSON fixture，避免以后改 struct 时回归。

---

<a id="faq"></a>
## 常见问题

### 找不到 `.env`

用 `-env` 指定，或把 `.env` 放到 `-dir`、其父目录或祖父目录。

### `DY_COOKIES` 为空

检查 `.env` 是否被正确加载；CLI 使用 `godotenv.Overload`，文件优先。

### 所有请求都空响应

- 检查 Cookie 是否登录态、是否包含 `UIFID`；
- 用 `-no-dynamic-mstoken` 对比；
- 用 `-debug` 查看请求路径；
- 降低频率或换 IP。

### 搜索只有卡片，没有视频

综合搜索是混合卡片，先看 `item.Type` / `item.CardUniqueName`：

- `1` → `AwemeInfo`
- `4` → `UserList`
- `6` → `RelatedWordList`
- `22` → `Music`

### 直播搜索拿不到房间标题

房间详情在 `Lives.RawData`，使用 `Lives.ParseLiveRoom()`。

### replay 报 `cannot unmarshal object into ... []string`

说明字段实际是对象数组，按 raw 定义新 struct，再 replay。

---

<a id="security"></a>
## 安全注意

`raw/` 和 `headers/` 可能包含：

- 账号相关数据；
- `Set-Cookie`；
- 签名后的 URL；
- 直播房间信息。

**不要提交到 git，也不要公开分享。** 仓库 `.gitignore` 已忽略：

```text
probe_out/
targets.json
```

`.env` 同样不应入库。
