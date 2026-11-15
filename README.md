<div align="center">

# LinkHarbor

**小红书 · 快手 · 抖音内容解析、管理与媒体下载**

以 Go 原生内核连接小红书、快手和抖音，统一解析、整理与本地下载。

[产品功能](#能做什么) · [抖音解析](#现在也能解析抖音作品) · [平台能力](#三平台能力一览) · [项目架构](#架构概览) · [开始使用](#从一条笔记到本地文件) · [构建运行](#构建与运行) · [开发文档](docs/README.md)

</div>

![LinkHarbor 三平台工作空间示意：展示本地笔记指标、实时下载速度、近七日完成结果、笔记构成、封面缓存与当前任务。](docs/assets/readme/workspace-ui.png)

LinkHarbor 是一个支持小红书、快手与抖音的桌面内容工作空间。粘贴笔记或作品分享链接，读取详情、预览媒体，再把需要的图片、视频下载到本地；小红书 LivePhoto 与抖音实况内容还可保存接口返回的静态图和动态视频配对素材。三种来源共用笔记库和下载工作台，账号、设置、内容与任务记录保存在本机。

它适合把分散的笔记整理为可检索的本地资料，也适合按作者收集内容、挑选不同规格的媒体，并持续管理下载任务。

<sub>四张配图使用内置 imagegen 重新生成，展示 LinkHarbor 工作空间、抖音解析、三平台笔记库与下载任务。图片为依据源码布局制作的界面示意，账号、内容和数值均为示例，非实际截图，细节以应用为准。完整提示词见[配图说明](docs/assets/readme/imagegen-prompts.md)。</sub>

## 能做什么

### 发现：从链接、搜索和作者主页开始

- **批量解析**：粘贴小红书、快手或抖音作品链接、短链或整段分享文本（小红书和快手也支持裸 ID），也可导入 UTF-8 文本文件；按来源使用对应平台账号，解析后预览并勾选。支持混合平台作品输入，作者主页与作品链接需分开提交。
- **搜索笔记**：提供小红书和抖音关键词搜索，结合类型、排序、时间与范围筛选，支持分页浏览和跨页勾选，补全详情后下载。
- **用户空间**：打开小红书、快手或抖音作者主页链接，浏览发布作品；小红书还支持查看可访问的收藏。笔记详情等作者入口也能直接进入用户空间。

### 现在，也能解析抖音作品

![LinkHarbor 抖音解析示意：输入作品链接或分享文本，使用抖音账号，预览视频、图文与实况素材后选择下载。](docs/assets/readme/douyin-parse-ui.png)

抖音作品现在可以进入已有的「解析 → 预览 → 入库 → 下载」流程。粘贴完整作品链接、`v.douyin.com` 分享短链或含链接的分享文案，应用识别来源后使用抖音账号，整理视频、图文以及接口返回的实况静态图与动态素材，复用媒体选择、文件命名、下载任务与本地预览。

也可以在「用户空间」打开抖音作者主页，分页浏览发布作品；在「搜索笔记」选择抖音平台与账号，进行综合作品搜索，再补全详情并下载。搜索筛选支持作品类型、综合 / 最多点赞 / 最新排序、发布时间与搜索范围。抖音收藏列表、用户搜索和直播能力尚未接入桌面界面。

抖音输入形式（尖括号内容需替换为实际 ID 或分享码）：

```text
https://www.douyin.com/video/<作品ID>
https://www.douyin.com/note/<作品ID>
https://www.douyin.com/slides/<作品ID>
https://v.douyin.com/<分享码>/
https://www.douyin.com/user/<sec_uid>  # 作者主页，单独提交
```

带 `modal_id` 的合法抖音页面链接也可识别。**抖音请使用明确的平台链接**：裸数字 ID 仍按原有快手规则处理；主页分享短链请先在浏览器展开，再使用完整主页链接。

**接入状态**：抖音功能代码与离线闭环已完成，真实账号、CDN 媒体访问、搜索分页标识及原生桌面验收仍待完成。搜索缺少必要分页标识时仅展示已获取结果，不承诺可继续翻页。详细证据与待验项见[抖音实施进度](docs/16-douyin-integration-plan.md)。

### 三平台能力一览

| 能力 | 小红书 | 快手 | 抖音 |
| --- | --- | --- | --- |
| 作品链接、分享短链与批量解析 | 支持 | 支持 | 已接入 |
| 图片、视频与本地下载 | 支持 | 支持视频与图集 | 已接入视频、图文与实况素材 |
| 作者发布列表 | 支持 | 支持 | 已接入 |
| 关键词搜索 | 支持 | 暂未接入 | 已接入综合作品搜索，分页待实网确认 |
| 作者收藏列表 | 受访问权限限制 | 暂不支持 | 当前 SDK 未提供 |
| LivePhoto 配对保存 | 支持可用的静态图与动态视频 | 不提供此媒体类型 | 保存 SDK 返回的静态图与动态素材 |

三平台凭据分别管理，使用前在「账号管理」添加对应平台账号并校验：

| 平台 | 凭据与使用说明 |
| --- | --- |
| 小红书 | 填写当前登录账号的完整 Cookie；搜索、笔记详情与作者空间均使用小红书账号 |
| 快手 | 网页 Cookie 需包含 `kuaishou.server.webday7_st`；图集还需要直播站会话凭据；作品页、分享短链、图集与作者发布列表已接入 |
| 抖音 | 使用含 `sessionid`（或 `sessionid_ss`）和 `UIFID` 的完整 Cookie；缺少字段时校验会提示补全 |

### 整理：让内容成为可检索的本地笔记库

![LinkHarbor 三平台笔记库示意：小红书、快手与抖音卡片标明来源，支持本地搜索、媒体筛选、跨页选择与批量下载。](docs/assets/readme/library-ui.png)

三种平台解析后的内容都保存到本地，卡片显示来源平台。笔记库支持面向全部本地内容的搜索、类型筛选、排序、分页和跨页选择；可以查看媒体详情、重新解析更新资料，也可以单条或批量删除笔记、清理封面缓存。

多账号管理支持选择平台、手动填写与校验 Cookie、设置默认账号和查看可用状态。工作空间汇总笔记与下载概况，外观支持明亮、深色和跟随系统。

### 保存：媒体规格、文件组织和任务进度都可控

![LinkHarbor 深色下载工作台示意：三平台内容共用下载队列、进度、暂停恢复、失败重试和文件预览。](docs/assets/readme/downloads-ui.png)

| 能力 | 可以怎样使用 |
| --- | --- |
| 图片与图集 | 保存小红书图片、快手图集和抖音图文；按接口提供的候选选择，小红书图片还支持按 Scene 筛选 |
| 视频 | 默认选择最佳可用流，也可按编码各取最佳、下载全部流，或自选具体流 |
| LivePhoto / 实况素材 | 保存小红书或抖音接口返回的静态图、动态视频或两者，在清单中保留配对关系 |
| 下载配置 | 设置目录、命名模板和媒体规格；保存通用预设，也可对单条笔记单独调整 |
| 批量下载 | 从解析结果、用户空间、笔记库或小红书 / 抖音搜索结果勾选，每条笔记或作品对应一个任务 |
| 任务管理 | 查看进度、实时速度与趋势，暂停、恢复、取消，或重试未完成项 |
| 文件与记录 | 预览下载结果，通过系统打开文件或目录，单条或批量清理已结束记录 |

当前桌面产品聚焦 **小红书、快手与抖音作品解析、本地整理及媒体下载**。创作者发布、蒲公英、直播和 IM 等能力不属于当前桌面功能范围；底层库的能力不代表已经接入桌面界面。

## 从 Spider_XHS，到 LinkHarbor

LinkHarbor 从 [Spider_XHS](https://github.com/cv-cat/Spider_XHS) 的 PC 调用链发展而来。先将 `xhs_utils/xhs_core` 与 `xhs_utils/xhs_pc` 中的签名算法、Cookie 会话和请求处理迁移为原生 Go，再参考 `apis/xhs_pc_apis.py` 构建 PC API 层，整理笔记详情中的图片、视频流与 LivePhoto 候选。

在这套内核之上，项目加入 **Wails 3 桌面容器、React 交互界面、SQLite 本地存储和独立下载系统**，形成「配置账号 → 发现内容 → 解析预览 → 选择媒体 → 下载归档」的完整工作流。

快手能力由收录自 `streamget-go` 的原生 Go 库 `internal/platform/ks` 提供；抖音由 `internal/platform/douyin` SDK 经独立适配器接入。三平台内容转换为统一笔记与媒体模型，复用同一套快照、笔记库与下载系统，各平台保留独立的账号会话与请求逻辑。来源和能力范围见[快手 Go 工具说明](internal/platform/ks/SOURCES.md)与[抖音 SDK 说明](internal/platform/douyin/README.md)。

## 架构概览

应用由 `internal/app` 统一装配并管理生命周期。React 界面经 Wails 服务调用 Go 业务模块；平台路由按来源选择独立适配器与 SDK，媒体下载则使用专门的流式执行器。下图由 imagegen 生成，与界面配图保持同一视觉风格，展示主要调用与数据流；具体模块与路径以源码及下方说明为准。

![LinkHarbor 系统架构图：桌面界面经 Wails 桥接调用 Go 业务，按平台分发至小红书、快手和抖音 SDK，并复用统一模型、SQLite 存储及流式媒体下载。](docs/assets/readme/architecture.png)

三平台共享内容模型与下载流程；搜索分发目前支持小红书、抖音。业务模块通过自身声明的接口调用平台、存储与下载实现，具体依赖约束见[工程架构文档](docs/01-architecture.md)。

| 层次 | 职责 | 实现位置 |
| --- | --- | --- |
| Go 原生内核 | 签名、Cookie 会话、请求与传输 | `internal/platform/xhs/core` |
| PC API 与媒体解析 | 笔记、用户、搜索接口与媒体候选整理 | `internal/platform/xhs` |
| 快手内核与平台接入 | 快手签名、作品解析、作者列表与统一模型适配 | `internal/platform/ks`、`internal/adapters/ks`、`internal/adapters/router` |
| 抖音内核与平台接入 | 抖音签名与会话、作品 / 实况素材、作者列表及综合搜索适配 | `internal/platform/douyin`、`internal/adapters/douyin`、`internal/adapters/router` |
| 应用业务与存储 | 账号、解析作业、笔记库、下载调度与持久化 | `internal/modules`、`internal/storage` |
| 桌面交互 | 搜索、预览、选择、配置与任务工作台 | `frontend`、Wails 服务 |

核心算法在运行时直接调用 Go 实现，**不依赖 Python、Node 或 JS 引擎**。从源码构建前端仍需要 Node.js 与 pnpm。

迁移范围与对照记录见 [核心迁移说明](MIGRATION.md)、[核心迁移进度](PROGRESS.md) 和 [PC API 文档](internal/platform/xhs/README.md)。

## 从一条笔记，到本地文件

1. **配置账号**：进入「账号管理」，选择小红书、快手或抖音，填写该平台 Cookie 并校验。需要多个来源时，分别添加对应平台账号。
2. **找到内容**：在「解析笔记」粘贴一条或多条作品链接或分享内容，确认对应平台已有可用账号；也可以搜索小红书或抖音作品，或在「用户空间」打开三平台的作者主页。
3. **预览与勾选**：解析或补全详情，查看内容与可用媒体候选，勾选需要保存的笔记。打开详情时，解析输入与结果会保留。
4. **设置下载方式**：按需调整媒体规格、保存目录和命名，或复用已有预设；单条设置可以覆盖默认配置。
5. **下载并查看文件**：点击「下载所选」，在「下载任务」查看进度，完成后预览、打开文件或所在目录。

### 保存规则与使用边界

**任务如何恢复？** 切换应用页面不会取消后台任务。退出应用后，未完成下载会标为「已中断」，下次打开需手动恢复。暂停会清理当前未完成文件，恢复时从该下载项重新开始，已成功项保留；当前不支持字节级断点续传、下载限速与媒体 URL 自动刷新。

**LivePhoto / 实况保存成什么？** 小红书与抖音内容可保存接口实际提供的静态图和动态视频，并记录配对关系；当前不自动合成 Apple LivePhoto，也不进行媒体转码。快手视频与图集不会被标记为 LivePhoto。

**删除和覆盖如何处理？** 删除笔记保留下载任务、历史快照和已下载文件。删除下载记录默认只删记录；确认时可选择同时清理对应文件，共用或预先存在的文件会保留。再次下载默认覆盖目标同名文件，历史过滤会核对实际下载项与有效文件。

**哪些操作需要联网？** 搜索、用户空间和解析需要有效 Cookie 与网络访问；本地笔记和任务记录保存在本机。Cookie 更新后，请新建解析任务，旧任务不会自动切换凭据。

**同 ID 的跨平台作品能共存吗？** 当前作品与作者仍按原始 ID 存储；不同平台发生相同 ID 冲突时，会拒绝本次写入并保留已有数据，尚不支持同 ID 跨平台共存。

## 构建与运行

当前版本为 **0.1.0**。以下为 Windows 源码构建流程，应用构建产物名为 `linkharbor.exe`。

准备 Go **1.27**、Node.js **22.14 或兼容版本**、pnpm **10**，以及 Windows WebView2 Runtime。Wails CLI 版本应与本地 `go.mod` 中的 Go SDK 一致（当前为 **v3.1.0**），前端依赖以仓库 lockfile 为准。

从本仓库根目录执行：

```powershell
# 安装与项目匹配的 Wails CLI
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0

# 启动开发模式
wails3 dev
```

构建并运行正式版：

```powershell
# 在仓库根目录执行
wails3 build
.\bin\linkharbor.exe
```

Wails 构建任务会安装前端依赖、生成绑定并构建前端。平台依赖与工具链配置参见 [Wails 文档](https://v3.wails.io/)。

### 数据留在本机

开发版与正式版均使用可执行文件旁的 `data` 目录，与启动工作目录无关：

```text
bin/
├── linkharbor.exe
└── data/
    ├── desktop.sqlite     # 账号、设置、笔记与任务记录
    ├── downloads/         # 默认下载目录
    ├── cache/note-covers/ # 本地笔记封面
    └── webview/           # WebView 数据
```

下载位置可在设置中更改，或点击「恢复默认」并保存。应用不读取 `XHS_DESKTOP_DATA_DIR`；本地检查工具的 `-data-dir` 参数只用于显式指定检查目录。

## 开发与验证

| 入口 | 内容 |
| --- | --- |
| [开发文档索引](docs/README.md) | 架构、存储、业务流程与前后端契约 |
| [平台 SDK](internal/platform/README.md) | 小红书、抖音、快手 SDK 的入口、依赖方向与验证方式 |
| [进度台账](docs/07-roadmap-and-progress.md) | 实施阶段与验证状态 |
| [下载系统](docs/04-download-system.md) | 媒体选择、命名、并发与任务恢复 |
| [搜索工作区](docs/11-search-workspace.md) | 搜索分页、跨页选择与下载流程 |
| [用户空间与缓存](docs/12-user-space-and-cache-settings.md) | 发布、收藏、缓存与设置 |
| [快手 Go 库](internal/platform/ks/SOURCES.md) | 库的来源、作品能力与凭据说明；库接口与桌面功能的范围不同 |
| [抖音接入进度](docs/16-douyin-integration-plan.md) | 作品、作者、搜索的实施证据、实网与桌面待验项 |
| [抖音 SDK](internal/platform/douyin/README.md) | 底层接口、会话、媒体字段与 SDK 验证记录 |
| [本地检查工具](cmd/desktopcheck/README.md) | 离线解析、样本下载与持久化验证 |
| [配图与提示词](docs/assets/readme/imagegen-prompts.md) | LinkHarbor 三平台界面配图、架构图的源码依据与完整生成提示词 |

<details>
<summary>本地验证命令与实现约定</summary>

在仓库根目录验证后端与离线下载流程：

```powershell
go test ./...
go vet ./...
go run ./cmd/desktopcheck db
go run ./cmd/desktopcheck download -fixture-server -data-dir ./.task/download-check
go run ./cmd/desktopcheck inspect -history -data-dir ./.task/download-check
```

下载检查只访问本机临时媒体服务器，不需要 Cookie。更多离线解析与批量收集命令见 [desktopcheck](cmd/desktopcheck/README.md)。

在 `frontend` 目录验证前端：

```powershell
pnpm typecheck
pnpm lint
pnpm test
pnpm build
```

下载并发数指同时执行的笔记数，同一笔记内的下载项始终串行。应用时间戳统一为 Unix 毫秒，业务枚举使用 Go `int8`，前端使用生成契约。SQL 集中存放在 `internal/storage/sql`，SQLite 使用 `modernc.org/sqlite`。

小红书搜索每页 20 条、最多 50 页，单次下载最多 200 条；用户空间按平台游标分页，快手当前只提供发布列表。

</details>
