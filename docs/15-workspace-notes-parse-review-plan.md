# 工作空间、笔记库与解析体验改进审阅方案

日期：2026-10-08。状态：**IMPLEMENTED / 主体已实现，真实平台与原生窗口为VERIFY**。执行差异和验证记录见[14实施记录第11节](14-desktop-ux-implementation.md#11-工作空间笔记库与解析工作流)。下文保留审阅时的设计基线。

本文根据五项新需求和当前源码制定下一轮方案。产物为交互设计、技术设计、实施顺序和验收标准；本轮没有修改业务代码、安装依赖或访问真实平台。13、14文档保留既有实施历史，本方案经确认后作为相关页面的新目标。

## 1. 目标与审阅结论

产品任务是反复整理本地笔记：输入链接、核对解析内容、调整媒体、批量下载、管理本地资料。采用 Operate 模式，美观依靠真实封面、明确的数据层次、紧凑卡片和稳定操作位置。沿用现有明/暗/系统主题、OLED近黑底、系统中文字体、Ant Design 6和现有图标库。

| 需求 | 建议方向 | 关键实施条件 |
| --- | --- | --- |
| 工作空间去掉最近笔记、增加卡片与图表 | 四个指标卡片、下载实时趋势、近7日完成结果、笔记类型分布、需处理任务 | 新增有界聚合查询；复用唯一实时进度store |
| 笔记库更紧凑、可靠封面、删除与重解析 | 紧凑网格、单笔记一张本地WebP、单/批量管理 | 持久封面缓存、库移除语义、重解析引用恢复 |
| 解析页交互统一 | 常驻输入与默认配置、单/多条同一结果模型、每卡配置和详情Modal、一个下载提交入口 | 批量接口支持每笔记配置；快照级草稿与预览一致 |
| 用户空间分页报错 | 请求数量与响应保护上限分离，接受合法短页和合理超额页 | 已找到拒绝分支，但真实异常响应仍需核实 |
| TitleBar遮挡 | 高度56→48px；顶部控件向下展开、复杂表单改Modal、安全浮层边界 | 排查所有浮层，不用全局抬高z-index掩盖布局问题 |

建议同时移除工作空间“最近完成”名单和解析页“最近解析”名单，保留“今日完成”指标、当前任务与明确的作业恢复入口。代码中的解析名单名称实际是“最近解析”，不是“最近完成”；两者在本方案中分别处理，不误删下载完成记录。

## 2. 已核实的现状

下表为静态代码事实。行号是此次审阅时的定位，后续实施可能变化。

| 位置 | 当前行为 | 改进含义 |
| --- | --- | --- |
| [welcome/route.tsx:182](../frontend/src/app/welcome/route.tsx#L182) | 最近笔记占据主网格，底部另有最近完成列表 | 移除内容名单，空间用于可操作指标和趋势 |
| [workspace/service.go:49](../internal/modules/workspace/service.go#L49)、[workspace_repository.go:21](../internal/storage/workspace_repository.go#L21) | DTO和SQL专门读取最近笔记/完成摘要 | 一并清理不用的查询和字段，不只隐藏前端 |
| [workspace.css:867](../frontend/src/shared/styles/workspace.css#L867) | 网格最小195px、间距28×22px、封面4:5、标题至少45px | 封面与纵向留白是密度问题主因 |
| [notes/model.go:172](../internal/modules/notes/model.go#L172) | CoverURL从图片候选投影，只有远端URL | 没有笔记封面的持久文件缓存 |
| [download_media.go:16](../internal/bridge/download_media.go#L16) | 已有按任务/文件ID访问本地下载结果的资源handler | 可复用安全寻址方式，新增独立封面handler；现有下载缩略图不等于笔记封面缓存 |
| [notes/service.go:16](../internal/modules/notes/service.go#L16)、[note_service.go:21](../internal/bridge/note_service.go#L21) | 查询/解析接口已有，库删除与重解析命令没有 | 需要新增明确业务命令，前端刷新不等于重解析 |
| [0003_notes.sql:25](../internal/storage/sql/migrations/0003_notes.sql#L25)、[0004_downloads.sql:3](../internal/storage/sql/migrations/0004_downloads.sql#L3) | 当前快照、下载任务引用notes/snapshots，解析项也引用快照 | 不能直接DELETE笔记或级联删除全部快照 |
| [Workspace.tsx:218](../frontend/src/features/parsing/Workspace.tsx#L218) | 有job且未编辑时隐藏输入 | 必须改为独立且常驻的输入状态 |
| [Workspace.tsx:454](../frontend/src/features/parsing/Workspace.tsx#L454) | autoSingle把单条结果切换成内联预览+DownloadPanel | 当前代码不是自动跳转路由，但会改变整个结果布局，造成用户观察到的模式断裂 |
| [Workspace.tsx:551](../frontend/src/features/parsing/Workspace.tsx#L551)、[Workspace.tsx:588](../frontend/src/features/parsing/Workspace.tsx#L588) | 同时出现“下载已加载结果”和“下载所选” | 统一选择范围与提交入口 |
| [NotePreview.tsx:53](../frontend/src/features/parsing/NotePreview.tsx#L53) | 完整详情仍跳到笔记详情路由 | 提取可嵌入详情内容，Modal内完成核对 |
| [InputComposer.tsx:135](../frontend/src/features/parsing/InputComposer.tsx#L135) | 笔记/用户主页双模式，解析选项为长Popover，内部还有日期弹层 | 用户模式移出解析页；复杂选项进入Modal，减少嵌套浮层 |
| [batch.go:20](../internal/modules/downloads/batch.go#L20)、[preview.go:37](../internal/modules/downloads/preview.go#L37) | 批量snapshot_ids共用Config；自定义候选被拒绝 | 逐笔记配置不能仅靠前端Modal实现 |
| [runtime.go:239](../internal/app/runtime.go#L239) | 下载默认配置来自Defaults和设置中的输出目录 | 当前没有完整的可持久编辑“解析页下载默认配置” |
| [userspace/service.go:322](../internal/modules/userspace/service.go#L322) | 返回Items超过30条触发所报错误 | 不是“数量不足30”的判断，不能据此断言真实根因 |
| [user_fetcher.go:43](../internal/adapters/xhs/user_fetcher.go#L43)、[user_decode.go:65](../internal/platform/xhs/user_decode.go#L65) | 请求num=30，但解码允许原始单页最多200条、16MiB | 模块层将请求期望数量误当响应硬上限 |
| [window-chrome.ts:1](../frontend/src/app/shell/window-chrome.ts#L1)、[ThemeProvider.tsx:58](../frontend/src/app/theme/ThemeProvider.tsx#L58) | 56px、TitleBar层级popupBase+2000；Modal/Drawer/Image已预留顶端 | Tooltip默认向上，Popover/Select等仍可能落入TitleBar范围 |

## 3. 通用视觉与布局基线

- 普通控件高度32～36px，正文13～14px，辅助信息12px，数字使用tabular-nums；不随窗口宽度缩放字号。
- 重复指标/笔记卡片和独立图表工具可用Card，圆角8px，卡内边距12～16px；页面分组本身用无框网格与分隔，不把卡片放进大卡片。
- 明暗主题共用结构；蓝色只用于主操作和选择，绿色/红色/琥珀色表达真实结果状态。图表配色与状态口径一致，不靠颜色作为唯一编码。
- Ant Design优先：Card、Statistic、Progress、Tabs、Segmented、Form、Checkbox、Select、InputNumber、Modal、Descriptions、Table、Alert、Skeleton、Empty、Pagination、Dropdown。使用现有@ant-design/icons，工具按钮补Tooltip和aria-label。
- 布局以内容区实际宽度决定列数，展开/收起侧栏都稳定；超长标题、作者名、路径和错误信息可截断/换行，详情可查看全文。
- 笔记库和解析结果采用固定可用高度、内容独立滚动、底部操作/分页固定；保留已完成的下载页固定分页机制。工作空间为单一页面滚动，不再套多个纵向滚动区。
- 单条与多条不换页面结构、不突然自动导航、不在解析完成时弹出配置。Modal关闭恢复触发点焦点、选择和滚动位置。

## 4. 工作空间：数据与任务概览

### 4.1 页面组成

```text
工具行：解析链接 / 搜索笔记 / 用户空间        当前账号 / 刷新
指标卡片：本地笔记 | 下载中 | 需处理下载 | 今日成功
图表工具：实时下载速度（60秒）              近7日完成结果
下方网格：笔记构成与封面缓存                需处理 / 当前任务
```

指标是重复卡片；图表是有实际坐标、采样、摘要和交互的独立工具；下方任务列表不外套Card。移除最近笔记名单及其缩略图请求；建议一并移除最近完成名单，通过今日成功指标进入已有已完成Tab。

宽内容区两列图表、四列指标；中等宽度指标两列；窄窗口单列图表。首屏显示指标及至少一部分真实图表，不做欢迎页或巨型页面标题。任务区默认按“需要处理优先、进行中其次”最多6条，失败原因与进入目标任务的动作直接可见。

### 4.2 数据必须有明确口径

| 展示 | 数据来源与口径 | 交互 |
| --- | --- | --- |
| 本地笔记 | 可见笔记库总数，不包含已从库删除的记录 | 跳笔记库 |
| 下载中 | 复用下载页ongoing状态1/2/3/4/5/10；可区分实际运行、暂停和排队 | 跳下载中Tab，子状态可筛选 |
| 需处理下载 | 部分完成7、失败8、可恢复中断10；与下载中允许重叠，明确不是互斥组成 | 跳attention范围 |
| 今日成功 | 本地日边界[start,end)内、当前状态6的任务 | 跳finished+state+since/until |
| 60秒速度趋势 | progress-store已有有效采样；显示连接状态、运行/排队数量 | 悬停查看真实采样；断线保留最后数据、不补0 |
| 近7日完成结果 | 按任务finished_at_ms和当前终态聚合成功6、部分7、失败8、取消9 | 按日期和结果进入完成列表 |
| 笔记构成 | 图文/视频/未知为互斥类别；LivePhoto是附加属性，单独数字展示 | 点击进入类型筛选 |
| 本地封面 | 已缓存数量、失败/缺失数量、真实落盘字节 | 进入缓存设置或库管理 |

7日图不是“历史事件审计”：已被重新排队/重试的任务不算当前终态，旧日桶可能变化，不能写成历史成功率。首轮用堆叠柱图；实时速度用折线图；笔记类型用横向条形/Progress，不放只为了装饰的环图。

扩展Workspace Snapshot，移除RecentNotes，增加终态日桶、笔记构成和缓存摘要；建议移除RecentCompleted。SQL统一放`internal/storage/sql/queries/workspace`，同只读事务读取统计和摘要；客户端提交8个本地日边界，后端校验单调、范围有界及每日间隔合理，避免UTC分组和本地“今日”错位，兼容夏令时。

复用root唯一DownloadEventSync的结构事件；字节变化只更新store与折线，不能每秒查询SQLite。封面/删除/重解析的结构事件使相关统计失效。工作空间不可见时不额外轮询；解析任务仅可见且活跃时维持已有有界刷新。

图表建议使用懒加载`@ant-design/plots`的Line/Column，锁定实施时验证兼容的版本；当前package.json没有图表库。保留数字摘要与可访问数据表，关闭动画时仍可操作；全零、无历史和断线分别处理，假数据仅用于明确的离线fixture。

## 5. 笔记库：紧凑浏览与管理

### 5.1 卡片与页面结构

顶部一行包含类型Tabs、搜索、排序、图标视图切换与选择模式；第二行仅在批量选择时出现。内容区紧凑网格，底部为当前页及上一/下一页。既有50条游标分页先保留，视觉密度和数据库分页不混为一项改造。

| 项目 | 建议规格 |
| --- | --- |
| 网格 | 最小列宽176px，横纵间距12px；窄内容区可降至160px或2列 |
| 封面 | 固定4:3，object-fit:cover，不在列表中播放视频；完整画面在详情可检查 |
| 标题 | 13px、两行稳定高度约36～40px，短标题不导致卡片高度跳动 |
| 作者 | 20px头像、单行昵称，下载/更多按钮各自独立点击目标 |
| 状态 | 视频/图片数量/LivePhoto放封面角标；缓存状态异常时才显示小图标 |
| 卡片 | 圆角8px，caption间距8px，典型总高约220～245px；选中边框不改变尺寸 |
| 列表 | 56px缩略图、紧凑行高约72px，操作常驻可发现 |

目标验证：足量fixture下，1280×800且侧栏展开时至少5列、首屏两整行；1440×900至少6列；1920×1080进一步增加列数而不把单卡无限拉宽。实际以内容宽度、系统缩放和文本可读性验收，不用只缩小字号达到密度目标。

批量操作统一“全选本页 / 已选N / 下载 / 重新解析 / 删除”；跨页选择最多200条，服务端命令前重新核对有效记录。切换筛选保留选择计数，明确可能包含当前筛选外的选择；操作成功清理已处理ID，失败保留可重试项。删除末页最后一项后回到最近有效页，不显示空白页码。

### 5.2 删除语义

“删除”存在两个对象，建议都提供：

| 命令 | 用户可见行为 | 数据行为 |
| --- | --- | --- |
| 删除笔记，支持单/批量 | 笔记从库、库搜索/工作空间统计和库选择中移除，释放该笔记封面 | 采用library_deleted_at_ms逻辑移除，保留被任务/作业引用的快照与下载文件 |
| 清除封面缓存，支持单/批量及设置页清空 | 笔记文字及快照仍在，封面恢复远端或占位 | 删除对应WebP，持久标记用户已清除，普通浏览不马上再缓存 |
| 重新解析，支持单/批量 | 后台更新详情/链接和封面，界面显示逐项结果 | ForceRefresh，新建不可变快照，成功后切换当前快照；失败保留旧数据 |

库删除一次确认，说明“从笔记库删除，保留下载任务和已下载文件”。引用关系存在时不能物理级联清理，也不能把“清除封面”叫“删除笔记”。无引用数据的物理回收可后续单独做，不作为本轮交付前提；该保留语义是待确认的产品决策。

库移除采用事务更新可见性与版本；list/count/facets/ResolveSummaries/workspace都过滤。GetSnapshot继续服务已存在的下载/作业；普通库详情和新批量准备不得绕过可见性。运行中的下载无需取消；正在解析的旧作业晚到不能自动恢复已删除笔记。只有用户明确新解析/重解析该ID可恢复库可见性，提交阶段必须核对移除后的版本或开始时刻。

## 6. 持久封面缓存：每笔记一张WebP

### 6.1 对象和候选规则

缓存目的仅为笔记卡片封面稳定，不缓存整组图片、视频、LivePhoto动态视频或作者头像。每个note_id最多一个生效文件，历史快照不各存一份。

1. 视频笔记只取服务端明确提供的封面。当前Pretty模型的Video.Image只有文件ID、没有可直接下载的封面URL，现有展示来自Images；首先复用响应中的封面图片候选，不拿视频URL当图片，不增加抽帧/ffmpeg/GetVideoURL链路。
2. 图文笔记只取原始第一张图片，不因第二张更清晰就换图。第一张无有效候选时展示占位与原因，不悄悄缓存第二张。
3. 同一张图片优先WebDft，再其他DFT和url_default；其次PRE/PRV/WB_PRV及url_pre；再其他可用静态候选。PRE是需求中的名称，代码已有PRV/url_pre，需显式统一别名。
4. DFT请求失效可在同一图片的候选中降级PRE；不同scene精确相同URL只请求一次，保留签名query，不对CDN地址猜测重写。

封面选择为独立策略，复用现有规范化候选与Sources信息，不改全量下载的候选排序或删除Pretty中的其他媒体。远端CoverURL继续保留；新增本地展示地址与缓存状态，不能把不可变快照内的源URL改成机器路径。

### 6.2 编码依赖与格式

已核对官方`github.com/gen2brain/webp`：Go proxy当前稳定版本`v0.6.4`，依赖`github.com/ebitengine/purego v0.10.1`，要求Go1.23，符合本仓库工具链。该库CGo-free，默认优先动态libwebp（purego调用），找不到时使用WASM转译的纯Go实现；`nodynamic`会关闭动态路径。Windows动态模式依赖libwebp.dll/libwebpdemux.dll。

建议锁定v0.6.4并使用默认CGo-free路径，保证无DLL安装的Windows用户也可用fallback；不得写成“必须安装DLL”或把purego与CGO混淆。另以`CGO_ENABLED=0`和`nodynamic`执行编码/解码fixture验证便携回退，生产不强制nodynamic。用户若要求强制只走纯Go而非purego动态调用，需在审阅时确认这一差别。

建议缓存编码：长边最大640px、不放大、小图保留原尺寸、保持宽高比，`webp.Options{Quality:75, Method:4}`有损静态WebP；输出不保留无关源元数据。已有golang.org/x/image可用于缩放。候选优先可解码的JPEG/PNG/WebP，AVIF-only当前不应宣称支持：解码失败显示原因并尝试同图其他候选，本轮不顺带引入第二套编解码器。

### 6.3 路径、索引与展示

```text
<exe旁data>/cache/note-covers/<note-id摘要前两位>/<note-id摘要>.webp
<exe旁data>/cache/note-covers/.../.<摘要>.<generation>.tmp
SQLite: note_cover_cache（每note_id一行）
WebView: /note-cover/<note_id>?v=<generation>
```

扩展Paths中的CacheDirectory，Runtime统一所有权；不在cwd、系统浏览器缓存或下载目录落封面。文件名只来自后端生成摘要；handler按有效ID查询索引并使用os.OpenRoot限制目录，返回image/webp、ETag和私有重验证，GET/HEAD，不接受前端任意路径或任意URL。

建议索引字段：note_id、source_snapshot_id、source_fingerprint、generation、cache_state、suppressed、relative_path、bytes、width、height、cached_at_ms、attempted_at_ms、retry_after_ms、简短error。缓存状态用具名int8：Missing/Pending/Ready/Failed；用户清除用suppressed，避免“删除”被立即补回。源指纹只保留摘要，签名URL不明文重复存入缓存索引或日志。

Summary、CollectionItem、TaskPreview按需要添加local_cover_url/cover_state，GetNote/GetSnapshot添加独立展示字段。NoteCover集中采用“可用本地→远端→占位”并防止onError循环；首次本地加载404可刷新一次元数据，不无限重试。更新v后重置图片错误状态。

旧快照详情不能冒用当前快照的封面：若source_snapshot_id不匹配，历史快照使用其源图/已有下载文件，或明确标示缓存来自当前笔记。清除缓存时前端必须失效图片URL，防止浏览器继续显示已删除文件。历史原图、剩余图文和视频仍可能CDN失效，UI提供重新解析入口；一张封面缓存不等于全媒体离线保存。

### 6.4 写入、恢复与资源边界

- 在普通单条save和批量CompleteParseItem事务成功后均提交封面工作；不能只挂旧notes.Service.save，否则新批量解析漏缓存。导入/缓存命中也经过统一“确认封面”入口。
- 封面独立后台队列，建议2worker、最多128个待处理ID，按note_id合并；队列饱和留下Pending记录，worker有界补扫，不为每张图起无上限goroutine，也不让数据库写事务等待网络。
- 建议每候选超时15秒、总候选尝试最多4个；响应最大12MiB，DecodeConfig先验尺寸（建议最大16M像素）后解码；编码并发受控。缓存失败不使解析结果失败，不影响下载队列，失败原因可查看。
- 同目录临时写入、关闭、校验WebP后使用Windows兼容的原子替换方案发布，之后以generation条件更新索引；具体替换函数需Windows测试，不能假定os.Rename替换语义跨平台相同。
- 同note_id的发布与删除共用短临界区：替换前重查generation，文件发布和索引条件提交完成才释放；网络/编码在临界区外。失败清理只能删除该工作拥有的临时文件，不能误删后来版本；handler核对请求v与当前生效版本，删除状态不继续服务旧图。
- 数据库与文件系统不是同一事务：启动核对Ready文件是否存在、清理过期tmp、修复文件已写但索引未提交的状态；保留记录进行有界重试，不递归扫描整个data目录。替换期间只允许一个生效文件，临时副本结束即清理。
- 删除/清空先推进generation并置suppressed，再取消对应工作并删除文件；完成回填检查generation与库可见性，旧在途请求不能复活缓存。重解析显式解除suppressed；普通列表读取只读，不触发补全平台详情。
- 重解析时旧封面可短暂保留显示，新封面成功才替换；失败保留旧图并记录新图失败。全局清空与排队回填同样有版本保护；重启不能重放已清除任务。
- 已有库记录按用户查看的本页，由独立EnsureCovers命令后台补缓存，单次最多50条并合并请求；ListNotes/GetSnapshot仍只读，不启动后自动遍历全部笔记。源链接过期时说明需重解析，不能自动批量请求详情。被用户清除的记录不参与补缓存。
- 磁盘缓存不套搜索会话的30分钟TTL，不因为时间过去失去离线封面；按一张/笔记及编码尺寸控制增长。设置页显示真实文件数/字节/失败数和清理动作，预算值作为建议提示，不默认自动淘汰用户已缓存封面。
- Runtime关闭先停止提交、取消网络、等待worker和编码结束，再关数据库和transport。普通取消不能中断已开始的纯Go编码，靠像素/并发/输入边界保证有界结束，不让后台工作越过Close。

## 7. 重解析：恢复媒体而不是刷新列表

新增专用命令ReparseNotes，接受request_id、1～200个note_id、期望snapshot_id和可选访问账号。后端获取并校验当前记录，再按账号/凭据版本分组创建持久解析作业，config.cache_mode必须ForceRefresh。已有StartRefs写死Defaults，不能直接复用并以为绕过了详情缓存，需要显式支持刷新配置。

当前普通Summary和快照不携带完整NoteRef，只有原批量parse_items/ref_blob保存访问引用；旧单条队列引用仅在内存。因此建议新增笔记访问引用索引，按note_id+account_id+credential_version保护存储，复用现有Secrets和AAD规则。新解析落库时保存最强引用；旧数据可从可用parse_item引用解密后重新保护，不复制跨scope密文。没有引用可尝试受控的ID解析；权限/签名错误时该项要求补原链接，不能把缺token等同已成功恢复。

账号已删除/失效或凭据已变更时，UI请求选择可用账号；旧身份引用不能直接当新身份的有效token。重新解析创建新快照、保留旧快照，按账号版本和期望快照做提交保护；并发新解析已更新笔记时返回冲突/采用更新策略，不让较早请求覆盖更晚用户操作。

批量结果显示已更新、失败、缺失、账号不可用各自数量，逐项可重试；成功项不随失败重跑。默认不跳转、不展开全页任务日志，进行中状态贴在卡片/批量操作行，完成后刷新列表、详情、workspace与封面。正在下载的任务继续引用提交时快照，不自动改变其编码、文件清单或重写计划。

## 8. 解析页：常驻输入与统一选择工作流

### 8.1 页面结构

```text
固定输入工具：链接/分享文本输入（3～5行）       账号 / 导入 / 解析选项 / 解析
独立配置卡片：本次默认下载配置（媒体、清晰度、编码、目录、预设）
结果工具行：全部 / 可下载 / 失败    进度 / 暂停 / 重试 / 取消
可滚动结果：复选框 + 封面 + 标题 + 作者 + 配置摘要
            每卡左下“下载配置”                 右下“查看详情”Link
固定底栏：全选本页 / 已选N / 清除    下载文件与大小摘要    下载所选N条
```

输入和默认配置各是独立工具，不互相套Card。宽窗口可把输入工具与约300px配置工具并列；窄窗口上下排列，默认配置摘要和常用控件可见，高级项折叠。固定上方工具总高必须有上限，短窗口保持可编辑输入，不用隐藏输入换取结果空间；复杂完整编辑放同一配置Modal，确保结果区域仍能滚动。

“常驻”指无论空态、解析中、完成或失败都可见且可编辑，不再依赖jobID隐藏、不出现“编辑输入/收起输入”切换。输入草稿与当前显示作业分离；后台解析时可编辑下一批，重复提交受request_id幂等保护。新建下一批才切换显示作业，旧作业继续运行。

移除用户主页Tab及自动切换用户模式；笔记页只提交ModeNotes。遇到明确用户主页链接以行级校验说明去用户空间，提供直接入口但不自动改变模式、清空草稿或启动用户抓取。短链接展开后是主页也必须按来源失败/转交用户入口，不当笔记请求。旧mode=users/job路由仍可查看持久作业，作为兼容只读结果，不恢复“新建用户模式”。

删除底部最近解析/旧版单条名单及不必要轮询。补一个“解析任务”图标菜单或Modal，按需展示进行中/暂停/中断作业以继续工作；仅当打开旧legacy参数时请求对应旧记录，历史数据和兼容入口保留。

### 8.2 单条与多条相同行为

- 取消autoSingle结构分支。成功解析一条同样显示一张结果卡，不自动弹详情或导航；默认选中这一条以便一次点击下载。
- 多条结果直接进入多选模式，Checkbox始终可见；首次进入的第一页可下载结果默认选中（最多200），失败/跳过/未完成不可选。在用户首次修改选择、应用逐条配置或提交前，该页陆续成功项可以继续初始化选择；一旦发生上述操作就锁定自动初始化，持久记住用户取消过的ID，轮询不重新勾上。
- 后续加载页默认不自动加入下载范围，避免选择集合在提交时变化；“全选本页”只作用于显示的可用结果。自动初始化锁定后，新成功项不加入已确认选择，用户可全选更新本页；回看页面不再触发初始化。
- 改用有界分页浏览结果，每页50，跨页选择保留；已有after_ordinal游标可复用，回看已加载页无需网络，不需要新建远端页码跳转接口。失败筛选应走已有服务端state能力/补可用范围计数，不能把已加载第一页长度当全作业总数。
- 卡片封面/标题点击切换选择；详情Link和配置按钮独立，事件不冒泡改变勾选。author仍是单独AuthorLink；卡片内不嵌套button/link，Tab顺序清楚。
- 唯一主下载入口在底栏。删除“下载已加载结果”和各个直接下载图标；卡片下载配置只保存配置，不创建任务。0条时禁用并显示真实选中数量。
- 允许下载已经解析成功的选择集合，不要求整批结束；提交对snapshot+config冻结，此后新结果不加入这次请求。

### 8.3 默认配置与逐笔记覆盖

页面默认配置初始化为现有应用默认/所选预设，默认图文保存全部逻辑图片，每图片一个最佳候选；视频自动最佳编码/清晰度，沿用当前LivePhoto照片+动态视频策略。默认只设置通用规则，不含某快照的candidate_ids或图片序号。

本次默认配置立即影响没有对应字段覆盖的结果；每条覆盖采用字段级patch，最终配置为“页面默认 + 当前snapshot覆盖”。修改默认目录/编码不覆盖用户已单独指定的字段；卡片摘要显示最终配置与“已自定义”状态，Modal有“恢复默认”。逐笔记覆盖按job_id+snapshot_id保存有界运行期草稿，不用note_id把旧快照候选带给新快照。

默认配置卡可选已有Preset，“保存预设”沿用现有预设接口；“设为解析默认”需新增设置持久化，单独明确保存，不把每次编辑默默写成应用全局默认。目录包含在持久默认中的规则要明确，预设不带目录时继承设置中的目录。刷新页面加载失败保留运行期草稿和重试入口。

### 8.4 每条下载配置Modal

用AppModal与同一个配置表单，固定保存/取消底部；打开后按需加载该快照CandidateCatalog，取消不修改已应用配置。使用Tabs/Collapse组织常规、媒体选择和高级选项，不再从Modal套Drawer打开另一份表单。

| 类型 | 常用配置 | 边界 |
| --- | --- | --- |
| 视频 | 实际可用编码Select、实际分辨率Select、封面/正文开关 | 不支持的编码不出现或禁用；指定编码无匹配时需明确调整，不能静默换编码 |
| 图文 | 图片缩略图Checkbox，全选、已选张数、统一DFT最佳策略 | 默认全部，每逻辑图片选择一次；不能将候选规格数量当图片张数 |
| LivePhoto | 同一逻辑图片的静态/动态配对，加照片+动态/仅照片等既有策略 | 取消一张图片同时排除该图动态流，避免漏选仍下动态文件 |
| 所有类型 | 目录、正文、已有文件/去重/重试、高级导出 | 路径和最终计划由后端校验 |

建议新增snapshot范围的`selection.images.excluded_indices`，采用下载Catalog的1起算ImageIndex（Pretty image.Index是0起算，必须在边界转换），排除逻辑图片的静态及关联MediaMotion；不以一个ImageCustom候选ID伪装“这张图是否下载”。空列表代表下载全部；序号须属于当前快照并去重，全部取消且无其他有效内容时禁用提交。该字段不允许存进通用预设，也不得放进旧共用Config批量接口跨笔记套用。

下载Config建议升为schema_version=2，Validate/预设读取/旧任务重下兼容v1无排除列表的行为，现存持久计划不重写。不要改FirstIndex/LastIndex的旧含义。图片排除不影响独立视频封面缓存，也不能压缩或改写正式下载原图。

### 8.5 查看详情Modal

卡片右下使用`Button type="link"`，点击原地打开AppModal。复用并提取详情展示内容，而不是把detail-route整页挂进弹层：媒体预览、正文/标签/作者、媒体候选Tab、笔记信息、快照时间与解析警告；Raw/Pretty按需展示在同一Modal的Tab，不再要求跳笔记库或叠另一Modal。

建议宽度min(1040px, viewport-48px)，顶部/底部留安全间距、内部滚动；大预览采用object-fit:contain，窄窗口纵向布局。上一/下一条在Modal内浏览，详情切换不触发选择变化。视频/LivePhoto按用户点击播放，切换条目/关Modal停止；播放器快捷键不被列表导航截获。远端媒体失效显示原因及重解析入口，不把本地小封面当全尺寸原图。

详情内需要改配置时切换同一Modal的“下载配置”视图，保存后可回详情，不叠加Modal。独立笔记详情路由仍为库/深链接复用，不是正常解析工作流的必经步骤。

### 8.6 后端逐笔记批量计划与提交

新增PreviewConfiguredPlans/CreateConfiguredTasks，复用已有Planner和CreateDownloadBatch事务，而不是前端循环CreateTask制造半成功批次。旧CreateTasks/PreviewPlans继续支持共用Config，既有调用与请求指纹不漂移。

新输入逻辑：预览为`entries: [{snapshot_id, config}, ...]`，创建另含`request_id`并在每条entry提供预览的expected_plan_hash，1～200条。前端冻结每条最终完整配置，后端验证快照、库可用性、候选归属、排除序号、输出路径及计划边界；同一笔记多次出现时明确拒绝冲突配置，不静默取第一条。

新预览返回逐项PlanPreview或结构化问题、config/plan指纹、已知/未知大小；某项无内容仍可定位和修改。底栏展示“准备中/可下载N/需调整M”，详情和配置修改只重算相关缓存键；submit要求选择与配置修订和预览完全匹配，迟到预览不能启用提交。

正常下载一次创建一个批次，即使只有一条也使用相同提交模型；每条仍是独立任务，既有笔记并发和笔记内串行不变。创建时重新BuildPlan且与预览指纹匹配，整体成功才写事务；如有错误返回逐项原因，不落部分任务。用户可明确取消问题项选择后继续，不能静默丢项。

保留200条、64MiB批次计划、8MiB预览上限，幂等request_id+规范化完整输入指纹；网络失败重试同一冻结请求沿用ID，输入变更用新ID。完成后原地显示“已加入队列”和任务Link，勾选项标识已提交，不自动跳下载页；要重复下载使用明确命令，不因轮询或重复点击再建队列。

## 9. 用户空间分页异常：证据与修复设计

### 9.1 判断范围

所报文本只在userspace.Service中`len(result.Items)>30`分支出现。少于30条、0条且has_more=false在当前逻辑应合法；Adapter请求num=30，Decoder却允许最多200个原始条目。静态证据足以证明存在约束冲突，但不能证明上游为什么返回超额条目，也不能证明用户观察到的“小账号”与错误存在直接因果。

实施先用离线Fetcher/响应fixture复现31～200条被拒绝和1～29条合法；若真实小账号仍不同，采集去敏诊断：请求num、原始条目数、有效条目数、去重数、has_more、游标是否存在/是否变化、接口种类。日志只记录这些计数，不含Cookie、token、原URL或原游标。权限限制继续显示错误，不当空收藏。

### 9.2 建议最小修复

请求数量requestPageSize=30继续保持。另用maxResponseItems=200作为响应保护，和Decoder一致；删除模块中“实际返回不得超过请求数量”的假设。合理超额页完整接纳，按note_id去重，保持平台原游标，不截断前30条丢掉后续内容。UI每页对应一个远端响应，可显示实际数量31/60等，不宣称固定每页30个。

| 响应情况 | 行为 |
| --- | --- |
| 0条、has_more=false | 合法终页，空态，无额外请求 |
| 1～29条、has_more=false | 展示全部，禁用下一页 |
| 1～29条、has_more=true且游标有效 | 展示短页，允许下一页；不能用len<30判终页 |
| 31～200条、分页字段合法 | 完整接纳、记录数量诊断，沿平台游标继续 |
| 原始页全是重复ID、has_more=true且游标前进 | 展示暂无新增，允许继续；不自动无限补满 |
| 缺游标/重复游标、has_more=true | 不推进状态，明确要求重试或刷新 |
| 超过200条或16MiB | 有界拒绝，提示响应异常；旧内容仍在 |

仍保留8会话/400页、FIFO固定30分钟TTL、50远端页上限、凭据版本隔离、session对象身份校验、失败/取消不推进游标。计数总数只信明确total字段，不拿用户资料互动数或当前页条数补总数。

响应从最多30变为200会提高每会话引用上限，需要核对内存预算：最多50×200条轻量引用，所有集合有界；200是异常容忍硬上限而不是改成200条默认抓取。缓存key的size字段表达请求num，不误表示实际页长度。

旧CollectionFetcher.FetchUserPage与userspace用不同解码器，前者没有相同错误分支但有自身空页/游标校验。同步覆盖两条路径的短终页测试及响应大小保护，不先重写成通用分页框架。只有确认两者确实需要共享响应校验才提取小的解码适配。

## 10. TitleBar与浮层遮挡专项

### 10.1 根因与尺寸

TitleBar保持最高的应用窗口区域是前提；目前普通Tooltip默认top、部分控件可自动翻到top，且body Portal的碰撞边界是整个视口，包含TitleBar。Modal/Drawer/Image已有顶部偏移并不能覆盖所有锚定浮层。抬高所有popup的z-index会让其遮住窗口控制，不能作为解决方案。

建议TitleBar由56缩到48px，保持40×38px按钮和右侧12px留白、连续拖动区域；最大化/最小化/关闭/双击拖动行为不变。只由window-chrome导出高度并同步CSS安全变量，修改关联测试与所有Modal/Drawer/Image/message/notification偏移，不散落新48px魔数。

### 10.2 排查与交互改造清单

| 表面 | 当前风险 | 计划 |
| --- | --- | --- |
| TitleBar所有图标Tooltip | 默认top落在窗口上边界/高层栏内 | bottom，宽度有界，窗口控制本身一直可点击 |
| TitleBar打开用户Popover | 已bottomRight且独立高层级，仍需核对窄窗/自动翻转 | 保留该特例，内容向下，内部输入提示不撑出视口；不推广高层级到业务浮层 |
| 笔记库顶部搜索/排序/视图/更多 | Tooltip向上、菜单自动翻转 | 顶部Tooltip向下；Select/Dropdown向下并限制菜单高度 |
| 下载Tab/工具栏/页大小 | 工具栏靠顶，翻页Select靠底 | 顶部bottom；底部允许top但必须在安全区域内；保留分页不遮挡 |
| 解析选项Popover及DatePicker | 长Popover+嵌套日期面板 | 改AppModal表单；日期面板挂合适Modal浮层宿主、仍有边界 |
| 解析默认配置/逐笔记配置/详情 | 将增加多个复杂弹层 | 一个Modal同级Tab，不再叠Drawer/Modal；内部表单Select限制高度 |
| 搜索过滤/用户账号Select/账号管理Popover | 页面顶部及滚动后可能紧靠TitleBar | 明确placement和安全容器；长设置改Modal；兼顾已有侧边Tooltip |
| Sidebar Tooltip、设置页Select、所有Image Preview、confirm | 普通内容外/嵌套弹层，容器和层级可能不同 | 纳入全局清单，保留焦点/阻塞登记和已有大浮层顶端偏移 |
| 图表Tooltip | canvas/HTML图表库自行定位，可能绕过AntD配置 | 在图表绘图区内定位，有界高度；无法避让时用固定数字读数 |

### 10.3 共享安全策略

在外壳建立独立的业务浮层宿主，与滚动Content同级，覆盖TitleBar下方区域，不挂进overflow滚动卡片。安全矩形为：顶部TITLEBAR_HEIGHT+8、左右8、底部8px；宿主本身不吞点击，只有实际popup可交互。

优先用AntD公开能力：placement、getPopupContainer、ConfigProvider.popupOverflow、align、styles/classNames，以及Select/Dropdown的高度设置。ConfigProvider.getPopupContainer必须兼容无trigger的调用并为Modal保留正确宿主。**换宿主并不自动等于碰撞避让正确**：需验证当前AntD6.6.5对scroll/viewport边界的实际定位，顶部控件优先bottom并限制高度，底部再选择有空间的top。

若当前定位不能识别安全矩形，再做小范围SafeTooltip/SafePopover策略：开窗和resize/scroll测量触发点/内容高度，选择能完全容纳的方向并通过公开align修正；不监听全页面所有DOM变化、不修改库私有结构、不用负margin或transform盲移浮层。长到安全区域容纳不下的交互内容转Modal/内部滚动；禁用autoAdjustOverflow前必须证明选定方向可容纳，不能把遮挡改成窗口外溢出。

新详情/配置/删除确认用AppModal或confirmWithWindowGuard，窗口业务导航在阻塞期间禁用，原生控制保持可用。每个Modal关闭/路由卸载释放登记，焦点陷阱与返回焦点正确；不能因为业务弹层共用宿主漏掉层级、读屏或键盘行为。

## 11. 模块与契约改动范围

| 范围 | 预计修改 |
| --- | --- |
| paths、Runtime、资源handler | CacheDirectory、封面服务生命周期、note-cover handler、结构事件登记 |
| storage及集中SQL | 新迁移：库可见性/版本、封面索引、访问引用索引、解析默认配置；count/list/resolve、完成趋势；迁移编号按实施时最新版本分配 |
| notes/parsing | 单/批量快照落库后封面通知；库删除；引用保护；ForceRefresh重解析及提交竞态保护 |
| downloads | schema v1/v2兼容、逻辑图片排除、逐条Config预览/批次事务与指纹；复用原执行器 |
| workspace/cache桥接 | 有界统计DTO、移除最近名单、封面落盘统计；与内存会话指标分开展示 |
| Wails绑定与shared contracts | 用生成器更新，新增类型带具名int8状态、毫秒时间；不手写bindings |
| welcome、notes、parsing UI | 真实图表、紧凑库、管理操作、输入/默认/结果状态分离、共享详情/配置Modal |
| search/users兼容消费者 | 复用详情/配置内容，保留按需解析与后台任务；不能因拆组件破坏已有搜索/用户空间预览 |
| shell/theme/共享浮层 | 48px高度、浮层宿主/方向策略、阻塞与焦点；所有顶部控件逐项核对 |

保留既有SQL集中、int8枚举、毫秒时间、单实例data锁、原始媒体候选、笔记级并发、历史文件去重、后台任务不随页面取消等约束。UI改造不改变下载页三个Tab及固定分页，也不重新引入用户token路由或全媒体缓存。

## 12. 实施顺序与交付单元

每步完成相关测试和文档记录才推进，功能确认后统一生产构建，避免每个小视觉修改都跑全库或构建两个exe。

| 编号 | 工作与可独立验收结果 | 依赖 | 重点文件 |
| --- | --- | --- | --- |
| NP-01 | 用户空间数量约束修正，短页/超额/游标回归 | 无 | userspace/service、user_decode、user_fetcher测试 |
| NP-02 | TitleBar48px、浮层清单和安全策略，顶部关键控件可操作 | 无 | window-chrome、TitleBar、ThemeProvider、AppShell、共享浮层 |
| NP-03 | 单笔记本地WebP闭环，包括普通/批量解析、文件handler、删除竞态与重启恢复 | 无 | paths、runtime、封面模块/适配器、SQL、NoteCover |
| NP-04 | 库删除/清封面/重解析命令与访问引用，后端完整生命周期 | NP-03 | notes/parsing、storage、NoteService及生成契约 |
| NP-05 | 紧凑笔记库和单/批量管理，页码/选择/详情同步 | NP-02/04 | library-route、library-state、卡片样式/共享组件 |
| NP-06 | 逐笔记配置预览与原子批量提交，图片逻辑排除和v1兼容 | 无 | downloads/model/candidates/planner/preview/batch、DownloadService |
| NP-07 | 共享详情/配置Modal与解析页统一工作流、持久默认配置 | NP-02/03/06 | InputComposer、Workspace、NotePreview、detail-route、DownloadPanel、设置 |
| NP-08 | 工作空间图表与新统计、移除最近名单 | NP-03/04 | workspace模块/SQL、welcome route、home styles、图表懒加载 |
| NP-09 | 关键闭环、原生视觉验收、交付构建与实施记录 | 全部 | 相关测试、docs/14、README、bin |

优先做实际分页错误与浮层，再打通“一张封面持久可读”及管理，再实现“一批笔记各有配置的一次提交”，最后组合UI和真实概览；不先做能点击但后端不支持的配置按钮。

## 13. 验收矩阵

### 13.1 后端行为

| 主题 | 必须覆盖 |
| --- | --- |
| 分页 | 发布/收藏0、1、29、30、31、60、200条；短页has_more=true；重复ID/游标、取消/失败重试；201条/16MiB拒绝；缓存和身份隔离 |
| 封面选择 | 视频封面、图文只第一张、DFT→PRE降级、PRE/PRV别名、同URL去重、缺首图、AVIF-only失败不拖垮解析 |
| 编码/文件 | JPEG/PNG/WebP到真实可解码WebP、640px不放大、超字节/像素拒绝、无DLL+CGO_ENABLED=0、nodynamic回退、Windows替换、重启修复 |
| 封面生命周期 | 普通save/批量CompleteParseItem/缓存命中、同note合并、旧请求晚到、清空/单删/批删后不复活、失败保留旧图、关闭不泄漏 |
| 库管理 | 有下载/作业引用时删除不破FK、list/count/facets同步、可见性过滤、重复命令幂等、在途解析不能恢复删除记录 |
| 重解析 | ForceRefresh确实走远端、成功新快照/失败旧快照、缺引用/旧账号/凭据变更、200条边界、并发快照冲突、既有任务计划不变 |
| 配置与批次 | 各条不同编码/清晰度/目录、取消图像同时排除实况、全不选、候选跨快照拒绝、v1旧任务/预设、重复note冲突、原子提交、幂等ID指纹冲突与既有上限 |
| 概览 | 本地日边界、全零、互斥类型+LivePhoto附加属性、删除总数、重试后终态桶、跳转范围一致、事务统计不混代 |

使用假的Fetcher、内存/临时SQLite和本地图片fixture验证，不为自动测试读取真实Cookie或调用平台。新schema使用隔离旧版本数据库做迁移测试；在本方案审阅阶段不执行迁移。

### 13.2 前端闭环

- 输入在空态/运行/完成/错误下始终可见可编辑；不存在用户模式切换、最近名单或两套下载按钮。
- 单条与多条结果布局一致；默认选择/手动取消/后续加载/筛选/跨页选择符合第8节，实际提交范围始终可见。
- 一次点击详情Link可核对正文、全部媒体候选及解析警告，不先去笔记库；取消配置不改变已应用设置。
- 修改页面默认只影响未覆盖字段；恢复默认、快照改变、返回页面、预览迟到、请求失败重试都不会用错配置。
- 下载已选一次创建原子批次；提交后继续编辑下一批，旧后台任务继续；重复点击不会重复入队。
- 缓存404/远端失效可退化，清除后不立刻重缓存；删除/重解析成功清理相应选择和query，失败保留可恢复内容。
- 详情/配置Modal复用对搜索/用户空间消费者无回归；播放器键盘、关闭卸载、焦点返回与阻塞登记正确。
- 图表无样本/断线/全零处理真实；读屏可获取数字和数据表，reduced-motion关闭动画。

### 13.3 视觉与原生窗口

一次批量检查1280×800、1440×900、1920×1080及窄内容窗口，明/暗、侧栏展开/收起；原生Windows另验125%/150%缩放、窗口拖动/最大化/最小化。最多一轮缺陷修正后确认，避免无边界视觉微调。

检查库卡片列数/完整可见行、长标题/路径/中英编码、0/1/50/200结果、Modal内部滚动及固定底栏。打开顶部与底部的Tooltip、Popover、Select、DatePicker、Dropdown、Image Preview、confirm及图表提示，实际popup矩形均在安全区域；窗口控制和拖动区域始终可用，没有被遮/截/移出窗口。

最终相关Go测试/vet、前端针对性测试、pnpm check、pnpm build通过后构建；涉及共同契约和迁移时做一次完整回归，不对只改间距的批次重复全量。原生未验证必须标VERIFY，离线截图和jsdom不能作为原生通过证据。

## 14. 待审阅决策

五项用户要求视为已确认；以下是从源码补出的建议默认值，可在实施前一次调整：

| 决策 | 推荐基线 | 原因 |
| --- | --- | --- |
| 最近完成/最近解析 | 工作空间最近完成名单与解析页最近解析名单一起移除，用指标和按需任务恢复代替 | 避免同一已完成信息多页重复 |
| 删除范围 | 库移除+释放封面，保留下载文件与被引用历史；另提供清封面 | 满足管理操作且不破持久任务/外键 |
| 默认选择 | 首次第一页成功项初始化选择；用户首次操作后锁定，后续页不自动加入，取消不会恢复 | 保留少操作，同时不扩大已确认下载范围 |
| 封面参数 | 长边640、Quality75、Method4，一笔记一文件，无时间TTL | 紧凑卡清晰、占用有界、离线可读 |
| WebP运行方式 | gen2brain/webp v0.6.4默认purego动态优先+纯Go回退，CGo-free | 符合指定依赖，用户无DLL仍可运行 |
| 图片选择 | 取消逻辑图片同时取消其LivePhoto动态流 | 与用户“不要这张”的直觉一致 |
| 配置持久化 | 本次编辑即时生效，“设为解析默认”明确保存；逐条覆盖运行期有界保存 | 避免临时选择污染全局偏好 |
| TitleBar高度 | 48px，按钮保留原大小，浮层另做结构修复 | 减少占高且保留窗口控制可用性 |

已知待证事实：真实平台超额响应的具体形状、实际封面响应是否存在仅文件ID情况、AVIF-only比例、AntD当前浮层定位对安全宿主的处理、WebP fallback性能及最终图表包版本。它们有明确验证点，不阻塞方案审阅，也不能在实施记录提前写成已验证。

## 15. 依赖资料

- [gen2brain/webp v0.6.4 README](https://github.com/gen2brain/webp/blob/v0.6.4/README.md)、[go.mod](https://github.com/gen2brain/webp/blob/v0.6.4/go.mod)：CGo-free、purego依赖与nodynamic语义；Go proxy查询于2026-10-08。
- [Ant Design Tooltip](https://ant.design/components/tooltip)、[ConfigProvider](https://ant.design/components/config-provider)：placement默认top、公开align/getPopupContainer及popupOverflow能力；实施以项目安装6.6.5类型和运行行为核验。
- [12 用户空间与缓存设置](12-user-space-and-cache-settings.md)、[13 原体验重构方案](13-desktop-ux-reconstruction-plan.md)、[14 实施记录](14-desktop-ux-implementation.md)：既有约束与历史交付依据。
