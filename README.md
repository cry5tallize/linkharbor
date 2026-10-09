# XHS Desktop

模块：`github.com/cry5tallize/xhs_spider_desktop`。Wails 3 + React + Ant Design，SQLite 使用 modernc pure Go driver。

P3 主要业务已实现：批量/用户逐页解析、全部视频流/图片变体、自定义候选、LivePhoto 配对、规格筛选、命名模板、下载预设与批量创建笔记任务。支持分享文本/短链/UTF-8、固定/按来源分配账号、筛选/缓存/raw、暂停恢复/失败项重试；下载保持笔记并发、笔记内串行及实时进度/历史。

## 运行

从 desktop 目录执行，使用 Go 1.26.8、Node 22.14 或兼容版本、pnpm 10 和 Wails CLI beta.27。

```powershell
wails3 dev
wails3 build
.\bin\xhs-desktop.exe
```

开发版与正式版统一使用可执行文件旁的 `data` 目录，与启动工作目录无关。例如 `bin\xhs-desktop.exe` 对应 `bin\data\desktop.sqlite`、`bin\data\webview`。未设置下载位置时使用 `bin\data\downloads`；设置页可另选目录，也可点击“恢复默认”并保存。

应用不读取 `XHS_DESKTOP_DATA_DIR`，不使用 AppData/不同构建配置的独立目录，不包含数据搬迁逻辑。

下载并发设置指同时执行的笔记数；同一笔记的下载项始终串行。SQLite/DTO 时间戳为毫秒，应用枚举为 Go int8，前端直接使用生成枚举。SQL 全部在 `internal/storage/sql`。

首次使用：添加账号 → 解析页粘贴一条/多条链接 → 勾选结果 → 按需在卡片“下载配置”选择编码、图片和目录 → 底部“下载所选”创建任务。“查看详情”原地打开Modal，输入始终保留；结果沿用可编辑的默认下载配置，单条设置可覆盖默认。在统一下载任务页暂停、恢复、取消；已完成Tab查看文件结果、重试未完成项或创建新的重下任务。

搜索笔记：选择搜索账号、关键词、类型/排序/时间/范围 → 搜索 → 上一页/下一页浏览并跨页勾选 → 补全详情 → 下载。每页20条，最多50页/1000条，单次下载最多200条；全选只选择本页，已加载页面直接切换，未加载下一页才请求。后端cachex采用FIFO，8会话/400页，固定30分钟到期。分页旁查看来源，数据库图标跳转设置页的统一缓存指标。已提交的解析和下载任务持久保存。设计与边界见 [搜索工作区](docs/11-search-workspace.md)。

用户空间：侧栏打开用户主页链接/ID，或点击搜索、笔记详情、预览中的作者进入。发布/收藏各自保留页码与选择，默认请求30条，最多50页；支持预览和跨页下载。没有可靠总数时只展示已加载数量，按游标顺序获取新页。资料64项、发布/收藏合计8会话/400页，FIFO与固定30分钟TTL。设置页采用外观、下载、缓存指标、本地数据与版本四类卡片；指标区按需刷新，区分前端切页与后端命中。详见 [用户空间与缓存设置](docs/12-user-space-and-cache-settings.md)。

体验重构：窗口顶部TitleBar全宽、48px高，Logo/导航位于下一行，支持应用内后退/前进及快速打开用户。解析结果、笔记库、下载记录等作者可直接进入用户空间。笔记库搜索/类型/排序覆盖本地全部笔记，50条分页与跨页选择，下载前核对当前快照。下载统一为全部/下载中/已完成三个Tab，可有界批量暂停/恢复/重试，已完成按结束时间一致分页。工作空间展示指标卡片、60秒下载速度、7日完成结果及笔记构成，已移除最近笔记和最近完成名单。主体与离线回归已完成，原生视觉保留VERIFY，详见 [实施记录](docs/14-desktop-ux-implementation.md)。

笔记库使用紧凑卡片及固定分页，支持单条/批量删除、清封面和重新解析。每笔记只缓存视频封面或图文第一张，优先DFT、其次PRE/PRV，压缩为最大640px的WebP，存入`data/cache/note-covers`；使用`github.com/gen2brain/webp`的CGo-free purego动态优先/纯Go回退。删除笔记保留下载任务、历史快照与已下载文件。清封面后普通浏览不立即补回，重新解析可重新缓存；重解析失败保留旧资料。设置中的缓存区可查看占用及清空封面。用户主页统一在用户空间处理，解析页不再提供用户模式。

下载工作台：默认紧凑列表卡片，纯图标切换网格，悬停显示视图名称；切换保留已加载页面、搜索与勾选，返回恢复上次视图。任务仅有全部/下载中/已完成三个Tab：下载中包含排队、准备、运行、暂停、等待重试、可恢复中断；已完成包含成功、部分完成、失败及取消，卡片保留真实状态和结束时间。独立下载历史页面和导航已移除，旧链接自动跳转统一页。支持已加载任务全选（最多200条），选择按钮显示选中态和数量，批量失败项保留选择。预览Drawer展示大媒体区和文件导航，提供系统打开、打开目录及暂停/继续/重试操作。全应用滚动条采用明暗独立颜色和10px轨道，暗色主画布为OLED纯黑。数据目录仍为同级`bin/data`。

下载指标位于右下角悬浮卡片：总速度、下载中数量、排队/准备数量、后端本次运行传输量和最近60秒速度趋势；可收起，返回页面时恢复收起状态，查看预览或弹窗时隐藏。速度及历史由Go后端计算采样，前端仅展示快照。速率窗口3秒、历史窗口60秒且最多60点，闲置不追加零样本，历史按时过期；断线/快照过期显示未知实时值。关闭服务停止定时器并清空采样缓存。窄/矮窗口改为页尾布局。

笔记库单条/批量重解析、详情页重解析和解析页的强制重新获取统一使用Ant Design Message进度提示，同一条提示更新完成数量和进度条，切页继续显示，成功后自动关闭；失败/暂停可查看任务。反馈最多8组、最多监控10分钟，终态或关闭时停止轮询、清理查询与定时器；监控到期不会取消后端任务。

下载任务已使用动态分页器，移除“条数/已加载”文案和加载更多：默认20条/页，可切换50/100条，页码按当前筛选总数生成，支持直接跳页。每次只展示当前页，本页全选与跨页选择保留；失败翻页保留原页，返回恢复页码，总数减少时校正有效页。最新分页构建已同步到`bin/xhs-desktop.exe`与`bin/xhs-desktop-next.exe`。

下载记录支持单条及批量删除（最多200条已结束记录）。单条从“更多操作 → 删除下载记录”进入，批量从选择工具栏进入；确认框可勾选“同时删除已下载文件”，默认只删记录。笔记库和笔记快照不受影响；共用或预先存在的文件保留，文件清理失败的记录保留供重试。进行中任务需先取消并等待停止。

解析笔记也支持点赞列表复制的`/user/profile/<用户ID>/<笔记ID>?xsec_token=...&xsec_source=pc_user`链接：使用最后一段笔记ID，保留访问参数，不将其识别为单纯用户主页。

默认媒体选择为 Best；可改为每编码最佳、全部或自选流，图片支持全部变体/Scene/自选。LivePhoto 可选静态/动态/两者，清单记录配对。笔记库和解析结果勾选后可以批量预览/创建（一笔记一任务）。保存预设可复用规格筛选和命名模板。Range、限速、URL 刷新及跨快照强身份过滤在 P4。暂停清理当前未完成文件，恢复从该项重新开始；已成功项保留。退出后未完成任务标“已中断”，需手动恢复。

## 本地检查

```powershell
go run ./cmd/desktopcheck db
go run ./cmd/desktopcheck parse -note-file ./internal/xhsapi/testdata/note_response.json -data-dir ./.task/local-check -out ./.task/notes-pretty.json
go run ./cmd/desktopcheck inspect -data-dir ./.task/local-check

# 仅用本机媒体服务器完成视频/LivePhoto/图文三类下载
go run ./cmd/desktopcheck download -fixture-server -data-dir ./.task/download-check
go run ./cmd/desktopcheck inspect -history -data-dir ./.task/download-check
go run ./cmd/desktopcheck collect -fixture -mode users -data-dir ./.task/parse-check -out ./.task/users.json
go run ./cmd/desktopcheck download -fixture-server -all -data-dir ./.task/all-media-check
go test ./...
go vet ./...
```

frontend 中使用 `pnpm typecheck`、`pnpm lint`、`pnpm test`、`pnpm build`。详细计划与状态：[docs/README.md](docs/README.md)、[阶段台账](docs/07-roadmap-and-progress.md)。

离线 import/collect 使用真实 SQLite 与本地样本；collect 创建明确标注的合成账号，无真实 Cookie 或请求。download fixture 模式仅访问本机临时服务器。详情见 [desktopcheck](cmd/desktopcheck/README.md)。UI 由用户明确开始解析后才执行真实 API 请求。用户模式抓取发布笔记，达到限额显示“仍可能有更多”；更新 Cookie 后需新建解析作业，旧作业不会自动换用凭据。

原生自动化工具本次不可用，原生视觉和窗口交互留待手工复验；已完成 Windows 构建/启动、组件回归和真实 Wails 服务持久化验证。常规开发完成必要检查后即提交，额外全量复验在 QA 阶段进行。
