# 体验重构实施任务与验收

状态：IMPLEMENTED，UX-00至UX-07已完成代码与离线回归，UX-08自动检查完成，原生视觉/窗口交互保留VERIFY。视觉与交互依据：[13-desktop-ux-reconstruction-plan.md](13-desktop-ux-reconstruction-plan.md)。首页优先级已确认：指标与快捷入口优先。

文中`frontend/src/`和`internal/`均相对desktop目录；阶段内容保留原规划名称，实际文件与差异见文末实施记录。已有工作树有前几轮改动和用户工作，已保留。前端72项是上一轮基线，本轮18文件85项通过。

## 0. 执行规则

1. 按P0-P8顺序交付，每阶段有可使用的界面、相关测试和进度证据；不先拆所有组件却留下不可运行的中间状态。
2. 数据能力先于依赖它的界面；纯UI阶段不改变下载、解析与缓存语义。
3. 实施过程中更新本页状态和07台账；技术/交互决策改变同步13方案，不默默缩小需求。
4. 用户后续已明确开始开发；当前完成实现、离线回归和构建，不将原生视觉或真实平台体验标为已验收。
5. 不发真实平台请求、不运行Python，不使用此前卡住的Start-Process/Node detached启动方式；视觉使用可用既有环境或人工验收。
6. 不自动提交、推送或改git配置；完成阶段后提供变更与证据，由用户决定提交。

## 1. 依赖与阶段顺序

```text
P0 基线与共享规则
  -> P1 全宽TitleBar + 去重复标题/按钮
  -> P2 作者入口 + 往返恢复
  -> P3 本地列表/统计数据契约
  -> P4 笔记库
  -> P5 下载任务/历史
  -> P6 首页
  -> P7 设置/缓存
  -> P8 综合验收与交付
```

P3必须先定型，因为P4需要全量筛选/快照重校验，P5需要状态分组与准确数量，P6需要真实统计和可兑现的点击过滤。P7复用现有CacheService，不依赖首页统计接口。

| ID | 阶段 | 当前状态 | 完成门槛 |
| --- | --- | --- | --- |
| UX-00 | 基线盘点 | VERIFIED | 范围、关键数据、离线验收样例固定 |
| UX-01 | 外壳与标题 | IMPLEMENTED | 外壳/导航/弹层组件回归通过，真实拖窗与全宽像素待验收 |
| UX-02 | 用户空间入口 | IMPLEMENTED | 共享作者入口、来源账号、状态恢复与阻塞导航已接通 |
| UX-03 | 只读数据与列表 | VERIFIED | SQLite集成、DTO、分页、bindings通过 |
| UX-04 | 笔记库 | IMPLEMENTED | 全量搜索、传统分页、隐藏选择与最新快照准备回归通过 |
| UX-05 | 下载任务与历史 | IMPLEMENTED | 分组/数量/批量动作/历史时间集成与组件回归通过 |
| UX-06 | 首页 | IMPLEMENTED | 真实指标、快捷入口、刷新失败保留采样回归通过 |
| UX-07 | 设置与缓存 | IMPLEMENTED | 等高布局规则、缓存分层、保存与采样回归通过，像素待验收 |
| UX-08 | 综合交付 | VERIFY | 自动检查与生产构建通过；原生明暗/缩放/键盘窗口交互待手工 |

## P0 / UX-00：固定基线与测试样例

### 操作

- 查看git status与目标文件diff，保留前几轮代码和用户工作；确认生成契约与Go模型一致。
- 阅读13方案及已有06/10/11/12文档的生命周期、下载口径和缓存约束。冲突以本轮13的界面目标为准，业务规则以现有模块契约为准。
- 建立测试fixtures：空库、超过100条笔记、同毫秒不同ID、无作者/未知头像、离线导入、来源账号删除、长标题、长路径、部分解析失败、所有下载状态、无cache读取/只有在途请求/刷新失败。
- 如果现有原生程序可观察，保存本轮改动前支持视口的界面证据；若不可用，记录限制，源代码盘点不能被标成视觉截图。

### 产物与验收

范围固定为外壳、作者入口、指定业务页、首页和设置；baseline不改功能。现有AppShell、Workspace、Search、Users、Library、TaskList、Settings测试可以单项运行。

## P1 / UX-01：全宽外壳、TitleBar和内容顶部

### 主要文件

已有：`app/shell/AppShell.tsx`、`Sidebar.tsx`、`window-chrome.ts`、`app/theme/ThemeProvider.tsx`、`app/router.tsx`、`route-preload.ts`、`shared/styles/global.css`、`navigation-accounts.css`。

新增规划：`app/shell/TitleBar.tsx`、`route-metadata.ts`、`navigation-session.ts`、`shared/components/ContentToolbar.tsx`、`shared/styles/shell.css`。

### 实施步骤

1. 外层Layout竖向，Header顶层，下面body横向包含Sider与Content。Logo保持Sidebar内但被结构性移到TitleBar下方；不用absolute模拟两行。
2. 从AppShell提取窗口命令，保留异步busy保护、最大化事件同步、双击排除按钮和现有no-drag规则。
3. 集中路由metadata，补`/users`名称，详情返回路径明确；无页面大标题时提供可访问身份。
4. 加返回/前进的应用内历史记录，PUSH/POP/REPLACE/reload各有测试，不依赖假定浏览器可以回退。
5. TitleBar用户入口先接已存在`/users`页面的显式输入流程；P2完成共享校验与导航适配，不在全局拖动区直接触发RPC。
6. 移除解析/搜索/用户空间/笔记库/任务/历史可见PageHeading；把清空搜索、新解析、编辑输入、批量选择、刷新放进实际工具条。
7. 删除指定常驻跨页按钮；空状态只保留必要解决入口，不再复制到工具条。设置和账号同样避免重复标题，但添加账号和保存命令保留。
8. 保留统一56px弹层顶部、高层级、主内容单滚动和有界滚动恢复。Modal阻塞业务导航时窗口控制仍可操作。

### 验收

- Header DOM是body的前一个同级元素，实际rect.left=0且rect.width=viewport width；展开/收起侧栏均正确。
- Logo rect.top>=TitleBar底部；没有原来的左侧缺口，没有第一行品牌块占位。
- 鼠标从左/中/右拖动留白均可拖窗；窗口控制/返回/输入/Popover点击不会拖窗或误最大化。
- Drawer、嵌套Drawer、Modal、ImagePreview、消息通知不覆盖TitleBar；抽屉关闭按钮未被挤掉。
- 无过滤历史可退时返回disabled；过滤REPLACE不增加历史步数；页面标题与侧栏当前项匹配。
- 六个指定页面没有可见重复名称块，原操作仍可执行；下载任务/历史/笔记库没有被要求删除的常驻按钮。

测试：扩展`AppShell.test.tsx`及各页工具条交互测试；实际几何/拖动/缩放由真实WebView验收。

## P2 / UX-02：统一作者入口和往返上下文

### 主要文件

新增规划：`shared/components/AuthorLink.tsx`、`shared/navigation/user-space-target.ts`、必要的有界返回上下文helper。

接入：`NoteSummaryCard.tsx`、`parsing/Workspace.tsx`、`NotePreview.tsx`、`notes/library-route.tsx`、`detail-route.tsx`、`downloads/TaskList.tsx`、`TaskDrawer.tsx`、`SavedMedia.tsx`、`accounts/route.tsx`、`users/route.tsx`与各运行期state。

### 实施步骤

1. 统一校验与目标URL构造，AuthorLink给valid ID渲染Link；unknown仅文本，独立外链仍可明确打开浏览器。
2. 按13方案入口矩阵接入每个作者位置；有account_id直接传来源账号，无来源不临时GetSnapshot制造N+1。
3. 账号不可用时进入目标用户但不自动换身份；用户显式选择可用账号后才请求。
4. 除当前预览可读内容外不把token/原始分享链接塞入导航state或路由。
5. 给TaskDrawer的task/file参数建立受控同步；用户从Drawer作者离开再返回，恢复同任务/文件。
6. 解析与搜索保留既有查询和选择，笔记库先固定有界选择上下文，P4继续完善跨查询快照校验。
7. 有未保存设置离开提示仅针对dirty设置，指标浏览不触发；不因为普通跳转多加确认。

此阶段库作者可先用现有author_id/name实现name-only入口，来源账号缺省；P3补Summary投影后再升级头像和账号上下文，避免P2引用尚未生成的字段。统一入口必须兼容暂缺头像/账号而不产生额外详情RPC。

### 验收

- 参数化覆盖入口矩阵，至少搜索、批量解析结果、库网格/列表、下载队列/历史、详情与预览都可一次进入。
- 点作者不切换选择、不打开笔记、不暂停/下载；focus可见、Enter可用，未知ID不生成Link。
- 来源账号、无来源、禁用/删除账号、多账号同作者都有正确请求身份。
- 返回搜索恢复第2页与选择；返回解析恢复job和选择；返回库恢复条件/页码；返回历史恢复task/file/日期滚动。
- 进入用户空间不取消已有持久任务，不新增后台详情解析。

## P3 / UX-03：后端只读统计和本地查询契约

### A. 笔记查询

修改：`modules/notes/model.go`、`service.go`（Repository接口当前定义于此）、`storage/note_repository.go`、`sql/queries/notes/list.sql`；新增分类统计SQL和批量Summary查询SQL；`bridge/note_service.go`、生成bindings。

1. 扩展ListInput与Summary，补搜索/作者/分类/live/sort、头像及快照账号；排序与LibraryLiveFilter在notes定义int8枚举，不导入parsing造成循环依赖。
2. 参数化items/total/facets查询，数据同读事务；页50条、limit边界合法；cursor排序表达式保持一致。
3. 添加最多200 note ID的“当前Summary/快照”批量查询port与桥接，保持输入顺序与缺失ID结果，不循环GetNote。
4. 服务端验证search长度、枚举、cursor和ID；LIKE特殊字符不成为通配语义，恶意字符由参数化处理。

### B. 下载查询与命令

修改：`modules/downloads/model.go/service.go`（Repository接口当前定义于service.go）、`storage/download_repository.go`、`sql/queries/downloads/list.sql/history.sql`、`bridge/download_service.go`。

1. 新增int8状态分组及facets/total查询，旧group=0/state查询兼容；需处理集合不含Paused。
2. ListInput补`until_ms`且时段采用`since<=time<until`；点击今日完成能得到与首页一样的集合。
3. 历史新增history_at_ms统一分页与日期口径，返回next cursor与显示一致；既有表不重写历史记录。
4. 新增有界批量暂停/恢复/重试命令，逐任务调用既有Service状态机，最多200 ID、结果逐项、重复ID去重，不绕过事件发布/claims/文件清理。
5. 批量动作遇状态已变更时返回冲突或已经达成状态，不静默执行不符合条件的动作；剩余选择前端按结果处理。

URI中的`group=active/attention`由前端adapter映射到生成int8枚举，RPC不另创字符串状态体系。facet计数应用关键词/作者/时间/batch，但排除当前状态选择；未知group和state拒绝。Stop/Resume允许的状态以现有worker与SQL guard为准；补重复batch request_id校验和有界结果复用，不能仅靠按钮disabled宣称幂等。

### C. 首页统计

新增规划：`modules/workspace/model.go/service.go/repository.go`、`storage/workspace_repository.go`、`sql/queries/workspace/`、`bridge/workspace_service.go`；修改`app/runtime.go/run.go`注册与生命周期。

1. 实现13方案Snapshot，字段名称、计数集合和上限固定；没有N+1和平台调用。
2. 读事务取得counts及少量轻量列表；task_highlights合并解析/下载有限摘要，类型用枚举，不读取全部parse_items。parse_active独立聚合，避免最多5条列表截断后误判没有活动解析；kind对应独立的状态枚举字段。
3. 注册Wails服务，更新shared/contracts和shared/bridge；生成TypeScript不手工复制模型。
4. 查询计划与模拟大库验证；仅必要时新增下一序号迁移，不编辑已经部署的0001-0008迁移。

### 验收

- 第二页以外的搜索、同时间tie-breaker、NULL发布时间、LivePhoto重叠、未知枚举/取消查询通过。
- 总数没有因JOIN放大、facets与条件一致；返回列表和统计不读取raw/Cookie。
- 历史完成先后与启动先后不同的样例仍分页不重复/不漏项；时段边界用half-open区间。
- 首页本地笔记数不等于快照数；今日完成按任务尝试计算；中断重启与失败重试后计数正确。
- 批量命令部分失败、并发状态变化、200上限、旧接口调用兼容通过。
- Runtime关闭取消统计读操作，不产生新goroutine/Janitor泄漏；bindings生成无非法模型。

## P4 / UX-04：笔记库重构

修改：`features/notes/library-route.tsx`及test/API、新增`library-state.ts`和局部样式；复用NoteCover/AuthorLink/CreateDownloadDrawer。

1. 工具条直接开页，输入debounce、类型与排序字段绑定新契约；后端筛选替代rows.filter，计数来自Page。
2. 50条游标页、已加载页回看；切条件清页面cursor但保留ID选择；选择/视图/页码上下文有界保存。
3. 网格固定封面与两行标题，列表用稳定列；unknown字段、超长名字和图像失败都有占位。
4. 全选本页、跨筛选总选择、200上限和clear selection分清；作者点击永不等同选中整卡。
5. 下载准备批量校验当前snapshot，展示不可用项并复用计划预览；不要把老Map里的snapshot当最新版。
6. 刷新从第一页重新读取，选择保留并校验；用户返回页能复用缓存而不重复创建下载准备。

验收：全库搜索/清筛选/快速输入响应隔离、grid-list切换、跨页隐藏选择、最新快照、缺失ID、返回作者空间、长标题/封面失败均通过。结构可访问和分页焦点不跳失。

## P5 / UX-05：下载任务与历史重构

修改：`TaskList.tsx/test`、`DownloadMetrics.tsx`、`TaskDrawer.tsx`、`EventSync.tsx`；新增轻量TaskRow/TaskToolbar与局部styles，API绑定P3命令。

1. 移除常驻跨页标题区，指标行保持紧凑，状态分组和搜索占主工具条；history不插入队列速度指标。
2. 待处理为默认结果，数量来自后端facets；状态和搜索变化使用placeholderData保留旧内容，旧内容动作不可提交到新查询误选。
3. 行布局固定身份/进度/操作轨道，进度仅订阅该task；下载完成不重排整屏焦点行。
4. 单项busy按ID维护，独立任务可同时操作；批量有界ID命令提供部分结果、重试入口和条件数量。
5. 历史常见时间范围可见，超过3缩略图显示+N；TaskDrawer保持媒体按需加载，task/file参数受控。
6. 复用唯一EventSync；只有结构性变化刷新列表与counts，不为每个row或首页再订阅SDK。
7. 作者link、目录/文件失败、重试与重下区分、断连同步保持现有可信行为。

验收：所有状态主动作、Unknown/0兼容、批量部分失败、一个任务busy不禁用全部、日界与排序、断连修复、旧历史无预览、保存文件已移动；行点击与作者/媒体/命令互不串扰。

## P6 / UX-06：首页工作概览

修改：`app/welcome/route.tsx`；新增`features/workspace/api.ts`、必要只读投影及局部home样式/test，现有路径仍为`/`。

1. 删宣传标语和偏好占位卡；按用户确认的指标/快捷入口优先布局，4个链接指标和3个主要入口第一屏可见。
2. Snapshot读取与progressStore速度分开；账号状态复用accounts query，不发账号自动校验请求。
3. 指标点击使用明确定义的全局scope，不能继承旧页面记忆过滤导致数量与目标不符；普通侧栏导航仍恢复原context。
4. 最近笔记最多4条、任务摘要最多5条、最近完成最多3条；真实封面和作者入口按需加载，行有明确内容目标。
5. 首次/刷新loading预留尺寸；局部错误不将真数据清0；旧采样标时效，手动刷新可重试。
6. EventSync结构变化及命令invalidate统一workspace key；首页活动解析补偿刷新仅可见时开启、卸载清理。
7. 本地午夜/时区/休眠恢复更新日界，进入目标历史页使用同区间。

验收：空库、无账号、大库、真实0/未知区分、同笔记多快照/多次下载、今日边界、快照失败、离开页面无轮询泄漏；所有metric和quick link一次到目标且scope吻合。

## P7 / UX-07：设置卡片与缓存可视化

修改：`features/settings/route.tsx/test`、`CacheMetricsCard.tsx`、`shared/styles/user-settings.css/global.css/workspace.css`；新增`cache-metrics.ts`、`CacheOverview.tsx`、`CacheRequests.tsx`、settings局部style；后端search模型补完成数并重新生成契约。

1. 清理旧settings margin与错位规则；同排stretch、body flex、共同min-height且内容可增长，窄Content单列。
2. 主题radio控件标准化预览尺寸与当前生效状态，图标+文字+选中标记；下载目录/并发字段清楚，错误在Card内。
3. 一个缓存query共同提供概览和请求Card，默认不是两张宽Table；header刷新与采样状态统一。
4. 命中率概览与容量5行分开：命中率有样本分母，占用bar有数字；原始计数放详细折叠区。
5. 命名容量淘汰/到期/主动失效，不合成含糊斜杠数；前端切页和后端cache.Get分开。
6. 请求四行显示次数/失败/平均耗时；只有在途请求时不报0ms；无历史数据不画趋势或推导P95。
7. `section=cache`滚动/可访问定位保持；refresh失败保留采样；save/undo/theme preview/revision原样回归，cache refresh不影响dirty。
8. 先定义纯数据投影函数测试，异常分母/容量为0安全处理；不得为了“直观”改变FIFO、TTL、Stats来源。

验收：桌面同排上下边界误差<=1px，长路径和validation不截断；浅/暗/跟随主题；五行占用区不横向溢出；0样本、并发在途、失效和刷新失败；保存主题及连续编辑revision、目录chooser取消、缓存定位均通过。

## P8 / UX-08：合批验收与桌面交付

### 回归矩阵

| 维度 | 场景 | 证据 |
| --- | --- | --- |
| 外壳 | 展开/收起、resize、最大化、Drawer/嵌套/图片/Modal/通知 | 组件测试+原生几何与窗口交互 |
| 页面顶部 | 所有目标页首屏、大标题/指定按钮删除 | 路由测试+视口截图 |
| 用户导航 | 入口矩阵、缺ID/账号、多账号、回退恢复 | 参数化交互测试 |
| 本地库 | 100+记录、搜索第二页、时间tie、selection200、snapshot改变 | SQLite集成+组件测试 |
| 下载 | 状态矩阵、批量冲突、progress revision、连接缺口 | 既有事件/状态机测试+新交互 |
| 首页 | 指标准确/点击一致、日界、加载/错误、无账号 | 只读SQL/bridge+组件测试 |
| 设置 | 卡片等高、长路径、主题、口径、手动刷新失败 | 纯投影/组件+几何截图 |
| 可访问性 | Tab顺序、Enter/Escape、radio方向键、focus可见、aria名称 | 自动检查+人工键盘 |
| 性能 | 大库分页、事件无重复、无媒体自动播放、页面卸载清理 | 查询计划/请求计数/监听测试 |

### 自动检查命令

每阶段先运行相关文件或包，不反复全量测试无关内容。共享外壳/生成契约/后端查询交付时进行完整回归。以下均从desktop或标注目录执行，带工具超时：

```powershell
# desktop
go test ./internal/modules/notes ./internal/modules/downloads ./internal/modules/workspace ./internal/storage ./internal/bridge ./internal/app
go vet ./internal/modules/notes ./internal/modules/downloads ./internal/modules/workspace ./internal/storage ./internal/bridge ./internal/app
wails3 generate bindings -ts -i -clean=false
go test ./...
git diff --check

# frontend
pnpm check
pnpm test
pnpm build

# desktop，先确认bin存在且目标程序未运行
go build -tags production -ldflags "-H windowsgui" -o "bin/xhs-desktop.exe" .
```

workspace包在P3新增后才运行针对它的命令；不要为计划阶段创建占位包。绑定生成安排在接口变更后、前端类型检查前。原生程序运行中不强制关闭，另名构建或等待用户正常退出。

### 视觉检查边界

首轮合批检查1280×720、1440×900、1920×1080的浅/暗，以及最小窗口侧栏收起、125%/150%缩放；记录TitleBar全宽、Logo位置、Card边界、文本溢出、Overlay顶部。集中修复首轮暴露问题，最多一轮确认，不无限抛光。

原生/WebView截图和实际点击才证明像素及窗口行为；jsdom只证明契约/交互/部分样式，不能证明TitleBar真正可拖或Card真正等高。环境不可用时保留VERIFY并明确人工验收项，不另启动禁止的后台服务器。

## 2. 后续开发者的完成记录模板

每完成一个UX-ID，记录：

```text
阶段：UX-xx
状态：IN_PROGRESS / IMPLEMENTED / VERIFIED（视觉缺证据保留VERIFY）
目标：实际完成的用户任务
修改文件：源码、SQL、生成bindings、文档
接口/行为变化：枚举、筛选口径、状态恢复、迁移
测试：实际执行命令、通过数量、失败原因与修正
视觉：视口/主题/截图路径或人工待验收项
偏离13方案：原因和最终决策
下一步：依赖项/遗留事项
```

## 3. 本轮实际实施记录

### UX-01与UX-02

- `AppShell`改为TitleBar与desktop-body上下两层，Logo留在下方Sidebar；`TitleBar.tsx`集中窗口命令，`route-metadata.ts`补齐用户空间/详情名称，`navigation-session.ts`维护有界PUSH/POP/REPLACE历史。标题使用紧凑h1，可拖动/按钮no-drag边界保留。
- 全局用户按钮打开Popover。用户输入主页/ID后路由只含规范化用户ID，完整访问链接放临时用户草稿；不在路由或导航state暴露token。
- 指定大标题与常驻跨页按钮移除，账号/设置同步去重；真实笔记标题、用户昵称、日期分组保留。工具条主要使用实际筛选/计数/命令，没有换成另一排功能宣传标题。
- 共享`AuthorLink.tsx`与`user-space-target.ts`接入搜索/用户列表、解析卡片/来源、库、详情/预览、下载行/抽屉；账号ID旁提供我的空间。无效用户ID不生成链接，点击作者不切换选择。
- 库选择保存在`library-state.ts`，下载选择保存在`task-view-state.ts`；任务抽屉及媒体选择由task/file路由状态恢复。搜索与用户列表沿用既有运行期恢复。
- `overlay-state.ts`及`AppModal.tsx`登记阻塞弹窗，TitleBar业务导航暂停而窗口按钮保持可用；`UnsavedSettingsGuard`为data router下dirty设置提供继续编辑/明确放弃入口，beforeunload也处理未保存状态。

### UX-03至UX-05

- notes.ListInput新增Search/AuthorID/Kind/LiveFilter/Sort，Page新增Total/Facets；Summary补头像及当前快照账号。读取items/count/facets使用同一只读事务；发布时间NULL游标归一为1，真实毫秒加2，保持同毫秒ID tie-breaker。
- 新增`ResolveSummaries`有序批量当前快照查询，最多200 ID；笔记库下载准备使用此接口，缺失项提供明确反馈。库页50条、已加载页即时回看，筛选是真正全库查询，选择跨筛选保留。
- 下载ListGroup支持全部/待处理/进行中/暂停/需处理，旧group=0兼容；Page提供Total/Facets，时间范围补UntilMS。历史按finished/started/created的同一表达式查询、显示及分页。
- `ApplyBatch`通过既有Stop/Resume实现暂停/恢复/重试，最多200 ID、去重、逐项结果、请求指纹冲突检查；运行期结果最多32请求、固定30分钟，不增加持久表。单项busy按task ID管理，批量busy仅限制相关任务。
- 任务页默认待处理，完成/失败等精确状态仍可查询；历史常用时间筛选直接展示，缩略图最多3个加剩余数量。抽屉关闭一次清task/file，避免两次路由更新互相覆盖。

### UX-06与UX-07

- 新增`modules/workspace`、`WorkspaceService.Snapshot`与集中SQL，counts/最近笔记/有界任务摘要/最近完成在只读事务中查询，不请求平台、不读raw或Cookie、不扫描文件。
- 首页四指标和快捷入口优先；指标链接到同一业务范围。解析/下载摘要状态枚举分开，显示完成/发现/失败数量；旧单条作业通过legacy参数可定位。
- 本地日界采用日历次日午夜，休眠/可见性变化重新采样；活动解析补偿刷新，下载结构变化由唯一EventSync刷新workspace，字节事件不触发统计SQL。详情解析完成后invalidate本地笔记和概览。
- 外观与下载使用stretch等列、共同min-height、可增长Card body；清理旧margin，主题radio有等尺寸预览和真实生效状态。没有增加仅为填空的设置。
- 缓存默认显示搜索页/用户页命中率和本地切页，容量5行使用占用条+明确数字；详细统计按需展开，淘汰/到期/失效具名显示。远端请求另一个同级Card，四类请求显示完成数口径耗时，0样本/只有在途分别处理。

### 实际组织与规划差异

- 未为简单工具条创建额外通用组件，未把TaskList全部拆成TaskRow/TaskToolbar；现有TaskRecord职责保持，避免抽象只搬运props。
- workspace及cache局部组件保留在既有路由/CacheMetricsCard内，纯缓存投影拆到`cache-metrics.ts`，没有新建通用仪表盘引擎。
- notes.LibrarySort实际使用SortFetched=0、SortPublished=1；与计划的默认0/最近解析1/最近发布2相比减少重复值。前端使用生成枚举，旧缺省请求仍是最近解析。
- 列表查询未增加索引迁移或全文搜索；先保持现有库结构与参数化有界查询，新增105条测试验证分页/筛选。超大库性能与原生像素属于后续实际环境验证，未声称已完成压力或视觉验收。

### 验证与交付

- Go全量测试、相关vet通过。新增SQLite覆盖105条全库筛选、LivePhoto facet重叠、同时间/NULL发布时间游标、当前快照批量核对、首页计数及完成时间历史分页。
- 新增批量动作测试覆盖有界输入、部分失败、去重、幂等重试与指纹冲突。
- 前端18文件85项测试通过；新增外壳历史、全局用户输入、modal阻塞、作者链接、库缓存翻页/全库搜索、批量暂停、首页真实指标/刷新失败和dirty设置导航检查。
- `pnpm check`、`pnpm build`通过；构建仍报告一个超过500kB的共享chunk提示，未放宽阈值或增加依赖。
- Impeccable机械检测对本轮主要UI目标返回空问题列表；这不是原生像素验收。
- Windows正式程序重新构建到`bin/xhs-desktop.exe`，使用同目录`data`；未提交，未启动额外服务，未执行真实平台请求。
- 原生1280/1440/1920、浅/暗、125%/150%缩放的卡片边界/窗口拖动/弹层焦点仍为VERIFY，交付时明确告知用户。

## 4. 下载工作台与全局滚动条深化

本节记录第一版图表方案，已被第5节的任务卡片方案取代。

2026-10-08：用户进一步要求优化下载页的图表/数据联动及全应用明暗滚动条，并确认优先“实时监控与快速处理”。本次沿用现有Ant Design与应用主题，优化下载工作流。

### 页面与数据

- 首屏使用不带浮动卡片的双列概览：左侧实时速度趋势，右侧待处理分布；随后是列表范围/数量、操作、筛选与紧凑任务行。窄窗口改为堆叠概览并降低图表高度。
- `DownloadMetrics.tsx`直接展示运行期60个秒级速度采样、总速度、下载中/排队、当前连接传输量、采样均速与峰值；鼠标查看采样点、键盘range选择、读屏数据表均可用。无采样显示等待，失联显示连接恢复及未知实时值，不把未知当作0。
- 新增`QueueDistribution.tsx`，使用现有Page.Facets，不从已加载50条推算总数。进行中/暂停/需处理为待处理集合中的互斥分类；比例分母为pending，全部按钮包含已结束任务。统计保留搜索/作者/笔记/批次/时间范围，忽略当前状态筛选。
- 点击分布条、待处理总数或全部入口修改同一URL筛选，保留其他查询条件；图表和列表选中状态同步。实时图表仍是所有任务的网络数据，与范围统计区分。
- 列表工具区随主内容滚动吸顶，窄窗口避免过高吸顶；列名/封面/作者/进度/动作明确对齐，选择框移至封面前，选中行有背景反馈。修正旧响应式网格位置对新版任务行的干扰。
- 新增已加载全选/反选，最多200条，清空选择及当前列表外选择数量可见；批量按钮展示适用数量、执行中状态。成功项取消选择，失败项保留并显示名称/原因；选中快照从最新列表派生，避免effect内同步setState。
- 状态分组的列表成员在实时事件后立即更新；目录打开采用逐任务busy，其他任务仍可操作。空待处理队列与无下载记录分别展示，并可查看全部任务。

### 全局滚动条

- 新增`shared/styles/scrollbars.css`覆盖主内容、侧栏、抽屉、表格、弹层、文本等原生滚动容器；移除侧栏独立thin覆盖。
- Chromium/WebView2轨道10px，滑块两侧各2px留白，最小拖动长度32px；主内容/侧栏/抽屉使用stable gutter。标准浏览器使用thin与scrollbar-color回退。
- 浅色thumb/track为`#818b9b / #eef0f4`，深色为`#626e80 / #1b2028`，对比度分别3.02:1、3.16:1；另有悬停与按下色，高对比度使用系统色。
- 下载速度使用独立青色语义token`#087e8b`/`#63d5d8`，需处理沿用危险色，当前选择沿用主色，明暗规则同源。

### 检查与交付

- 前端全量19文件90项测试通过，最终调整后下载相关3文件15项复验通过；新增图表筛选保持搜索、已加载全选/部分失败、空队列、实时分组及采样选择回归。
- `pnpm check`、`pnpm build`、相关`git diff --check`通过；本次未改Go后端或添加依赖。构建保留既有共享chunk提示。
- 使用隔离离线样例与Edge headless检查1440浅色、1280深色、800窄窗口、480紧凑视口，含选择状态；截图位于`C:/Users/y/AppData/Local/Temp/opencode/download-review/`。样例替换下载RPC/原生抽屉，临时源码已移除，未进入正式产物。截图不是原生Wails或真实下载验收；原生拖窗/缩放/实际媒体仍为VERIFY。
- 机械UI检测返回空列表；额外检查滑块与轨道对比度。未启动额外验收服务器，未访问真实账号/平台。
- 旧`xhs-desktop`运行期间，生产构建输出`bin/xhs-desktop-next.exe`，没有覆盖或停止旧进程。试用新版本前关闭旧程序，两个文件都使用同目录`bin/data`。

## 5. 任务卡片、预览Drawer与OLED主题

2026-10-08：用户否定图表主导的布局，明确要求任务优先、大小有层次的卡片、简洁指标、预览Drawer重排、TitleBar右侧留白及OLED暗色底色。本节为当前实现。

- 移除速度曲线、采样控件、均速/峰值与任务分布图；移除`QueueDistribution.tsx`。`DownloadMetrics`缩为总速度与下载中数量，状态数量仍在筛选栏内，不额外占用统计面板。
- 新增`DownloadTaskCard.tsx`：进行中的第一条任务优先展示为双列宽卡，其余为紧凑卡；网格三列/两列/单列响应式变化，大小层次由任务角色决定。真实封面、标题、作者、状态、文件进度和预览/暂停/恢复/重试分别组织；失败原因可见，批量选择及现有URL筛选保持。
- Drawer使用较大的媒体预览与右侧文件导航，超过8个文件提供搜索；窄窗口文件导航转横向缩略图。保留原图预览、视频/实况、正文、系统打开及file参数恢复，外部file变化不会强制重挂整个预览组件。
- Drawer顶部为笔记标题/作者/状态和保存结果，次级标签提供紧凑文件明细及任务信息；底部常驻打开文件夹和适用的暂停/继续/重试操作，使用既有桥接方法。预览区方向键不截获视频控件输入，加载失败可重试。
- TitleBar增加12px右padding，动作不压缩，左侧标题可截断，拖动留白可收缩；窄窗口按钮降至32px。
- 暗色主画布与Ant Design layout为`#000000`；卡片/容器`#111113`、弹层`#171719`、侧栏`#080809`，边框及滚动条轨道同步为中性近黑，保留明暗主题切换和语义状态色。
- 前端20文件93项测试、`pnpm check`、`pnpm build`及相关diff检查通过；新增Drawer操作/失败恢复和预览方向键回归，更新原图表测试为精简指标和状态筛选回归。机械检测返回空问题列表。
- 使用隔离合成下载数据检查1440浅色、1280 OLED及Drawer/紧凑预览截图，路径`C:/Users/y/AppData/Local/Temp/opencode/cards-review/`。使用既有背景图作为测试媒体，未新增正式媒体资产；临时检查源码已删除，无额外服务器或真实账号请求。原生Wails缩放/窗口交互仍需手工验收。
- 未运行中的主程序及上一版next文件均更新：`bin/xhs-desktop.exe`、`bin/xhs-desktop-next.exe`为本轮相同源码构建，继续使用`bin/data`。

## 6. List/Grid与范围栏精简

2026-10-08：按用户最新指令移除下载页待处理/进行中/暂停/需处理/全部的范围栏及其上方重复范围名称。直接进入下载页默认查询全部任务，包括完成记录；首页等明确group/state链接仍保留其业务范围，可通过标签或清除筛选恢复全部。

- 默认List：独立横向卡片将封面/标题/作者、状态、进度与操作排列在同一行，正常桌面样例约86px高；错误原因额外一行。选择框靠左，预览用图标入口，窄窗口自然分行。
- 保留Grid：首条进行中的任务使用宽卡；普通卡片14px内边距、12px间距、52x64封面，宽卡80x100封面，缩小速度字号及留白，样例宽卡约300px高。
- Ant Design Segmented提供带图标和Tooltip的List/Grid模式，视图写入view查询参数，最后布局保存在既有运行期task-view-state。返回页面恢复视图，不增加SQL/桥接接口；切换保留已加载分页、搜索、跨页选择和task/file定位。
- 实时指标合并到数量工具条，搜索与更多筛选保留。下载历史沿用原日期分组及筛选。
- 前端20文件93项测试、check/build通过；更新默认全部及分页口径测试，覆盖List/Grid切换不重新查询、不丢选择/搜索、返回恢复，以及明确group链接可清除。
- 离线合成样例1440浅色List、1280 OLED Grid、800/600选择状态检查通过，卡片内部未发现横向溢出；截图在`C:/Users/y/AppData/Local/Temp/opencode/layout-review/`。临时源码已删除，无额外验收服务器或真实平台请求；原生窗口交互仍VERIFY。
- 机械UI检测返回空列表；主程序与next文件重新构建为本轮版本，数据目录不变。

## 7. 统一下载任务与三个状态Tab

2026-10-08：按用户最新要求，视图切换不再显示List/Grid字样，“选择任务”按钮有明确样式，独立下载历史合并到下载任务，状态导航仅保留全部/下载中/已完成。

- List/Grid的Segmented使用纯图标、Tooltip与隐藏读屏标签；选择按钮改为6px圆角边框，激活采用主色边框/浅背景，显示已选数量和aria-pressed，执行批量期间不可退出选择。
- 新增后端ListGroup：GroupOngoing=5、GroupFinished=6，原枚举值保持。下载中包含1/2/3/4/5/10（排队、准备、运行、暂停、等待重试、可恢复中断）；已完成包含6/7/8/9（成功、部分完成、失败、取消），不把失败状态伪装成成功。
- SQL列表与总数按同一口径过滤，facets增加ongoing/finished，显示全库数量而非已加载页推算；已完成使用独立finished.sql，按finished/started/created时间及ID分页，正常列表保留创建时间查询。没有新增表迁移。
- 使用真实Ant Design Tabs，只保留三个标签；点击清除精确状态并保留搜索/作者/批次/时间/视图。实时重试后的任务立即离开已完成Tab，旧范围链接可通过筛选标签清除。
- 移除Sidebar下载历史入口、独立history路由loader及TaskList历史分支；统一卡片显示结束时间并保留打开目录、预览、失败重试与重新下载。文件结果通过同一Drawer查看，后台历史表/API仍供已有业务及CLI使用。
- 旧/history地址由LegacyHistoryRedirect跳转/downloads?group=finished，保留任务、file、state和时间参数；首页今日完成、最近完成列表及查看更多全部指向统一任务页。
- Go全量、相关vet通过；新增SQLite测试覆盖10种状态互斥分组/全量计数、结束同时间ID分页、时间过滤及失败重试后计数变化。Wails bindings由生成器更新。
- 前端21文件96项测试、check/build通过，回归包含无可见List/Grid、图标切换恢复、三Tab请求与搜索保持、失败结果动作、实时重试、旧路由定位及Sidebar/Home去历史入口。首轮EventSync测试仍断言旧history刷新，更新为统一downloads刷新后全量通过；视图多次交互测试的单项预算调整为10秒。
- 离线1440浅色列表、1280 OLED已完成网格、800/600选择态截图已检查，位于`C:/Users/y/AppData/Local/Temp/opencode/tabs-review/`；机械检测空问题列表。临时源码已删除，无额外服务器或真实平台请求；原生Wails交互仍为VERIFY。
- 主程序与next同步构建，数据目录不变，未提交。

## 8. 悬浮下载指标

2026-10-08：按用户要求将指标移到右下角悬浮卡片，第一栏移除总速度和下载数量，任务页的三个Tab及List/Grid保持。

- `DownloadMetrics.tsx`改为304px宽、8px圆角悬浮卡片，仅显示当前总速度、运行数量、排队/准备数量、本次连接传输量；数据来自唯一progress-store，无新增RPC、SDK订阅或计时器。
- 78px高实时折线配淡色面积，固定最近60个秒级采样，显示时间/速度尺度；鼠标查看采样点，键盘方向键/Home/End可选择采样，并提供读屏表格。没有采样时等待，断线不继续插入伪造0点，显示末次采样及未知即时值。
- 卡片可收起为速度/活动数量小条，收起状态保存在task-view-state运行期偏好；按钮aria-expanded、键盘焦点恢复、明暗主题边框及语义颜色保持。
- Desktop固定于右下，预留页面底部310px滚动空间，收起时96px；<=700px宽或<=650px高改为页尾卡片。预览task参数、重新下载Drawer及阻塞modal时隐藏，避免覆盖弹层与预览操作。
- 前端21文件98项通过，命令`pnpm exec vitest run --maxWorkers=2`；默认高并发下两个较长UI测试超时，降低并发后全部通过，未继续提高测试超时。check/build通过；本次未改Go后端。
- 新增收起/返回恢复、真实采样及键盘选择、断线保留采样、hidden/阻塞modal与工具栏无指标回归。机械检测无问题。
- 离线1440浅色展开、1280 OLED展开、800收起、600页尾截图已检查，卡片内无横向溢出，最后任务可滚动到悬浮卡片上方；截图在`C:/Users/y/AppData/Local/Temp/opencode/float-review/`，合成样例/临时源码已移除，无额外服务器或真实平台请求，原生Wails交互仍VERIFY。
- 用户当前主程序在运行，生产构建输出`bin/xhs-desktop-next.exe`，保持旧进程；关闭旧程序后可启动next，数据仍为`bin/data`，未提交。

## 9. 下载任务动态分页

2026-10-08：按用户要求去掉“x条/已加载x条”，将加载更多替换为真实页码分页器。

- `TaskList`由无限追加改为按筛选范围、页大小和页码缓存的useQuery。默认20条，可选50/100条；Pagination按后台total生成页码，直接跳页只请求目标页，列表只显示当前页，视图切换保留页码。
- 移除顶部计数文案，操作按钮右对齐，底部分页居中；悬浮指标、三个Tab及预览保持。本页全选替代已加载全选，选择仍按ID跨页/跨筛选保留。
- 翻页先读取目标页，成功后切换并回到页面顶部；失败保留原页并可重试。切换Tab/搜索时旧翻页响应不会覆盖新范围；每页大小变化从第一页开始。
- 页大小与选择保存在task-view-state，最多16个范围页码；已缓存页在30秒有效期内立即回看，事件invalidate保持动态。刷新失效同范围缓存，页数减少时回退到有效页并重新读取，不长期保留旧总数。
- 下载ListInput新增可选page：0保持旧游标模式，正数使用OFFSET页码，服务拒绝page与游标混用及越界输入。普通任务按创建时间、已完成按结束时间及ID稳定排序；items/count/facets仍在同一只读事务中查询，无新增表迁移。bindings由Wails生成器更新。
- Go全量及相关vet通过；SQLite回归覆盖直接读取已完成第二页、非满末页、超出范围仍返回当前总数，原游标测试保持。
- 前端21文件104项通过，最终命令`pnpm exec vitest run --maxWorkers=2 --testTimeout=10000`；原5秒时限的较长UI流程发生超时，收紧DOM查询范围后分页专项18项与最终全量均通过，未改全局Vitest配置。check/build通过。
- 新增直接跳页不读取中间页、缓存回看、跨页选择、返回恢复、失败重试、页大小、总数减少和旧异步响应隔离回归。
- 离线1440浅色列表、1280 OLED网格、600窄窗口末页截图已检查，分页器与悬浮卡片分别可见，路径`C:/Users/y/AppData/Local/Temp/opencode/pagination-review/`；临时源码已移除，机械检测无问题。无额外服务器、真实平台请求或git提交，原生窗口交互仍VERIFY。
- 主程序与next同步构建，继续使用同目录`bin/data`。

## 10. 固定分页与内部滚动

2026-10-08：修正布局为窗口剩余高度内的纵向flex：工具栏固定上方、任务内容独立滚动、分页器固定下方。移除整页扩高及外层滚动，翻页重置内部滚动位置；悬浮指标移至分页器上方，窄窗口仍在内容区内部。

离线浏览器连续切换20/50/100条，三次页面/内容高度及分页器bottom完全一致：桌面CSS高度649/440.58，分页器bottom705=视口705；窄窗口589/333.58，bottom645=视口645。截图位于`C:/Users/y/AppData/Local/Temp/opencode/fixed-pagination/`。仅进行对应回归、静态检查与构建，不重复全量业务测试。

## 11. 工作空间、笔记库与解析工作流

2026-10-09完成，依据15审阅方案实现；用户要求简短沟通及轻量测试，验证使用针对性命令，不重复全量业务回归。

- 工作空间移除最近笔记/最近完成及其SQL查询；四个Card/Statistic指标，懒加载Ant Design Plots的实时折线、7日终态堆叠柱图，笔记构成及最多6条任务。按客户端本地日边界查询，同只读事务读取统计。速度只消费已有progress-store，后台字节事件不查询SQLite。
- 笔记库改为176px最小网格、4:3封面、紧凑标题/作者/管理按钮、内部滚动与固定分页。单条/批量删除、清封面、ForceRefresh重解析；详情原地Modal。逻辑删除同时过滤库查询和统计，保留被任务引用的快照，旧解析不会恢复删除记录。
- 新增0009迁移与covers模块。每笔记一个摘要命名WebP，`data/cache/note-covers`；640px、Quality75、Method4，2个后台worker从持久待处理索引领取工作，没有额外无界内存队列。响应12MiB/16M像素/最多4候选，DFT失败降级同图PRE/PRV；普通及批量解析均在事务内登记。gen2brain/webp锁定v0.6.4，Windows使用MoveFileEx替换，generation与suppressed防止清除后晚到回填。缓存命中时检查文件缺失，重启恢复工作并清理临时文件；缓存失败不改变解析成功状态。
- 清封面支持单条/批量/全量；设置显示字节及缓存失败数。notes:changed只刷新有变化的封面和有界统计。新快照缓存失败保留旧文件，缓存索引区分待获取/已落盘快照，历史预览不误用另一快照的封面。
- 重解析复用既有加密parse_items引用并按账号分组，不额外建重复引用索引。没有可用旧引用时使用ID请求；权限或签名缺失仍可能需补原链接。新快照不会改变已创建下载计划，失败原资料保留。仅来源于旧版单条/导入的记录需要特别注意这一边界。
- 解析页移除用户模式、autoSingle、最近名单及“下载已加载结果”；输入常驻，默认配置可编辑/持久保存，逐条覆盖按字段合并。结果统一多选/50条分页，详情和配置分别原地Modal，唯一底栏提交。图片排除按Catalog的1起算序号，同时排除关联实况；Config v2兼容v1。新PreviewConfiguredPlans/CreateConfiguredTasks一次原子提交各条不同配置，预览hash核对、请求幂等及旧接口保留。
- 用户空间保持请求30条，响应保护改为200，与既有Decoder一致；合法短页及合理超额页不拒绝、不截断，不以不足30条判终页，原游标/身份/FIFO/TTL行为保留。
- TitleBar56→48px，SafeTooltip默认向下，独立安全popup宿主只用于锚定浮层；无trigger及body/documentElement调用保持body Portal，修正Drawer容器回归。解析长Popover改Modal，Modal内部高度有界，窗口阻塞和原生控制保留。

已执行：封面真实WebP编码/同图降级、逐配置预览/实况排除、批次逐计划校验/一次提交/幂等冲突、用户页1/29/30/31/60/200/201、删除/快照保留/晚到回填和概览回归；nodynamic纯Go回退单独通过。前端解析/配置继承/首页6项通过，库与外壳相关15项在修正Drawer宿主后通过（失败项单独复跑，不重复全部）。最后解析来源失败反馈补齐后，解析2项单独通过。

交付检查：`pnpm check`、`pnpm build`及相关Go vet通过；生产构建已同步`bin/xhs-desktop.exe`与`bin/xhs-desktop-next.exe`。只有图表懒加载chunk的体积提示，没有编译或类型错误。未启动验收服务器、未提交Git。

离线布局fixture使用本地应用位图及合成数据，未访问真实账号/API；1440×900概览图表、1280×800笔记库两整行卡片、1280×720深色解析和窄内容布局已检查。截图在`C:/Users/y/AppData/Local/Temp/opencode/note-workspace-review/`，临时前端入口已删除。虚拟时间下AntD动画/焦点不能当作原生验证；实际Popover/Modal、系统缩放和真实CDN仍为VERIFY。

## 12. 删除下载记录与点赞链接识别

2026-10-09：新增ActionDelete批量命令及DeleteFiles选项，复用已有200条边界、逐项结果、运行期幂等请求缓存。TaskList单条更多菜单和批量工具栏均进入AppModal确认框，默认保留文件；成功清理选择和详情路由，失败项保留并显示原因。只删除已结束任务，正在执行/尚未退出的worker不可删除。

存储事务按依赖顺序删除下载历史、尝试、finalize日志、claims、下载文件项、指标和任务，保留笔记/快照/批次请求。0010迁移记录最小删除请求标记，防止旧单条提交重试重新创建记录。文件清理使用记录中的实际Result和os.Root，校验文件身份、拒绝路径逃逸，不递归删除目录，只尝试清理空的父目录；其他记录共用、预先存在的文件保留，变化/占用/权限失败时记录保留。删除通过Hub触发NeedsResync，避免进度缓存显示旧任务。

前端识别先判断`/user/profile/<用户ID>/<笔记ID>`笔记，再判断仅有用户ID的主页；后端ParseNoteURL保留末段笔记ID及token/source，ParseUserURL拒绝嵌套笔记链接。未访问用户提供的真实链接，回归采用合成访问参数。

针对性验证：存储保留文件/删除文件/共用文件/文件变化四场景、批量删除与运行任务保留/幂等冲突、前后端链接分类通过；前端5项通过，18项未运行。`pnpm check`、`pnpm build`及相关Go vet通过，未执行全量测试。生产程序`bin/xhs-desktop.exe`与`bin/xhs-desktop-next.exe`已同步，UI机械检查无告警。

## 13. 后端采样与重解析Message

2026-10-09：按用户要求将下载速度计算及历史采集从前端迁移到Go Hub，工作空间和悬浮指标只消费生成的Metrics快照。EventBatch携带可选Metrics，Active/Changes提供当前快照，沿用唯一下载事件同步，无新增采样RPC。前端每秒tick及字节差分移除；仅保留快照/历史过期的单次deadline，卸载释放。

- 后端每秒采样；速率按3秒窗口内字节增量计算，3秒无更新归零。单任务差分点最多32个，紧凑状态最多4096项，终态删除；触及容量以Limited明确报告不完整指标。
- 历史有真实at_ms，严格保留最近60秒且最多60点；闲置不追加零，过期点清理。恢复/休眠超过速率窗口时重置基线，已下载内容复用不计为网络传输。本次传输数属于后端运行期，前端重连不清零。
- 回放ring只保存任务变化，不重复保存旧Metrics历史；Changes附带最新指标，避免闲置后回放仍持有过期采样。Close取消并等待Hub协程，停止两个ticker，清空pending/ring/指标和emitter引用，拒绝关闭后的Publish/Remove。前端显示缓存也限制60点、4096任务，关闭清空定时器/快照。
- 悬浮图和首页图使用后端时间戳定位采样，过期实时值不冒充当前值；断线不由前端补零、积累新的历史。

重解析新增根级ReparseMessageSync：bridge统一登记反馈，笔记库单条/批量、共享详情、独立详情及解析页ForceRefresh沿用同一Message。加载图标、13px标题、等宽完成数和细Progress条，稳定key更新提示而非每次新增；移除library的文字进度块和局部轮询。成功3秒消失，异常8秒并提供查看任务；暂停/中断/取消停止监控，原笔记数据保留。

反馈最多8组，每组最多10分钟；根组件维持进度查询，不因切换页面丢提示，终态解除观察，gcTime=0。到期仅停止UI监控，不取消Go作业。卸载取消查询、清空登记、销毁进行中Message并释放deadline；大批量按原账号分组作业合并显示总进度。

针对性验证：Go速度/时效/容量/Close和Metrics事件不保留历史回归通过；前端快照只读/过期/定时器释放、Message由进度切换完成/关闭清理及EventSync/悬浮指标9项通过。`pnpm check`、`pnpm build`及相关Go vet通过；主程序与next程序已同步生产构建。未运行全量测试。Message离线明暗截图：`C:/Users/y/AppData/Local/Temp/opencode/backend-metrics-message/message-light.png`及`message-dark.png`，临时入口已删除；原生窗口仍为VERIFY。
