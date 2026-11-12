# 实施路线与进度台账

更新时间：2026-10-05。当前阶段：P3a 批量/用户解析已提交，P3b 全部/自定义候选、配对/模板/预设和批量笔记下载已实现。P3 主要业务可使用，剩余高级配置、账号策略和 P4 可靠性按子范围继续推进。原生视觉交互与干净检出复验留 QA-02。

## 进度维护规则

状态使用 `TODO / DOING / VERIFY / DONE / BLOCKED / DEFERRED`。同一项只在实现、测试及验收证据齐全后标 DONE；有代码但未验收是 VERIFY。

每次开发只选可完成的连续闭环；开始填写任务状态/负责人，结束填写变更文件、验证命令/结果、commit 或未提交说明、限制。commit 未创建前不得编造 hash。需求变化在下方日志记录，并同步相关设计，不改已完成任务的历史编号。

用户要求每个阶段完成并验收后立即做命名 Git 提交，再进入下一阶段，不能等整个应用完成后一起提交。使用清楚的 Conventional Commit 标题，例如 P0 `docs(desktop): plan note-based download tasks and history`、P1 `feat(desktop): establish application foundation`；提交只包含本阶段授权改动，保留用户独立修改。

任务表是唯一应用进度入口。重大选型追加简短 `decisions/*.md`；错误/障碍注明可复现条件、下一步，不留只有「待优化」的条目。

## 阶段交付

| 阶段 | 目标 | 可运行交付与出口 |
| --- | --- | --- |
| P0 | 调研与计划 | 当前 docs 全部建立，基线、边界、验收和追踪明确 |
| P1 | 工程与生命周期基础 | 当前环境 Windows 构建、SQLite 迁移/设置、主题/懒加载 shell、启动失败/命令取消/资源关闭验证通过；干净检出与原生交互在 QA-02 复验 |
| P2 | 单条端到端闭环 | UI 保存/验证 Cookie → 详情候选 → 默认计划 → 单连接下载 → 实时进度 → 历史 → 重启查询 |
| P3 | 批量与完整媒体配置 | 多账号调度、用户逐页解析、失败重试；全部/自定义视频图片、LivePhoto 配对、模板与完整配置 |
| P4 | 下载可靠性与智能历史 | 有界笔记并发/笔记内串行、公平/限速、Range/分段、备用/刷新、笔记暂停恢复、默认安全覆盖、按项补缺和故障恢复 |
| P5 | 体验与发布验收 | 明暗/系统全覆盖、性能/泄露验证、Windows 包和干净检出复验、使用说明 |

P2 可以交付早期可测试版本，但仍需明确其只覆盖默认媒体与基础队列。完整需求达到 P5 才完成。可靠性不是全部等到 P4：P2 已要求取消、清理和安全写文件，P4 增强故障恢复与高级调度。

## 任务清单

| ID | 阶段 | 内容与明确验收 | 依赖 | 状态 |
| --- | --- | --- | --- | --- |
| PLAN-01 | P0 | 核对代码、建立 docs、链接/需求覆盖/状态一致性检查 | — | DONE |
| ENG-01 | P1 | app/bridge/modules 基础；删除演示循环/Greet；现有 xhs CLI 保持可用 | PLAN-01 | DONE |
| ENG-02 | P1 | 修正 build 配置忽略、应用元信息与构建任务；Windows 构建通过，干净检出在 QA-02 复验 | ENG-01 | DONE |
| ENG-03 | P1 | 核对并锁定 Wails/runtime/最新 AntD/Router/React 依赖；统一 pnpm/TS 脚本和生成契约 | ENG-01 | DONE |
| DB-01 | P1 | modernc writer/reader、PRAGMA、迁移/checksum/备份；从空库与失败迁移可恢复 | ENG-01 | DONE |
| DB-02 | P2→P3 | 单/批量/用户解析、加密访问来源/游标、笔记任务/历史/attempt/claims/journal、下载批次/预设已落地；完整查询与有效性扩展在 P4 | DB-01 | DOING |
| DB-03 | P4 | cursor/组合过滤/索引实测、短事务并发、清理与备份恢复；无全表 UI 扫描 | DB-02、HIS-02 | TODO |
| LIFE-01 | P1→P4 | 根取消/命令等待、账号 lease、解析/下载 worker、事件出口和数据目录独占锁已实现；基础提交恢复通过，长期故障/关闭验收在 P4 | ENG-01、DB-01 | DOING |
| FE-01 | P1 | 工程化目录、createHashRouter route.lazy、providers/shell/错误边界；产物确实拆页 | ENG-03 | DONE |
| FE-02 | P1→P5 | P1 Ant tokens、三主题、首帧镜像/监听清理通过；业务页面/原生视觉在后续复验 | FE-01 | DOING |
| ACC-01 | P2a | 账号 CRUD/默认/启用；Windows DPAPI；普通 DTO 无 Cookie；软删除清凭据 | DB-02、LIFE-01 | DONE |
| ACC-02 | P2a→P2b | 手动 GetMe 与解析共享 client/lease；按账号/凭据版本复用，轮换/禁用/删除取消、引用归零关闭；拒绝过时响应 | ACC-01 | DONE |
| ACC-03 | P3 | 固定/来源分配、凭据版本隔离、请求配额与失效/受限/限流暂停已实现；自动冷却/受控切换仍待实现 | ACC-02 | DOING |
| PAR-01 | P2b | 详情适配、全部候选/Partial warnings、单条 StartParse/GetParseJob/CancelParse、笔记/快照/原文查询，重启保留结果 | ACC-02、DB-02 | DONE |
| PAR-02 | P3a | 分享文本/UTF-8/短链展开、批量幂等及笔记去重、来源记录、持久队列、暂停恢复和失败项重试 | PAR-01 | DONE |
| PAR-03 | P3a | 多用户发布笔记轻量列表、分页/游标事务及背压、各 note 自己的 token 补全，重启可恢复 | PAR-02 | DONE |
| PAR-04 | P3a | 类型/日期/标题/LivePhoto/cache/raw 及页/数量上限；Limited/部分失败明确回传 | PAR-03 | DONE |
| DL-01 | P3b | 动态候选 ID、Best/PerCodec/All/Custom/Scene/过滤；LivePhoto 配对、命名模板、纯计划及单/批预览 | PAR-01 | DONE |
| DL-02 | P2c | 流式单连接/256 KiB buffer、长度/类型/SHA 校验、Root 临时文件/安全覆盖、journal/结算入库；无整文件内存缓存 | DL-01、DB-02 | DONE |
| DL-03 | P2→P4 | 笔记 pool/DB 队列/同笔记 claim/项串行、暂停恢复取消、热更新并发已实现；公平/限速/退避释放配额在 P4 | DL-02、LIFE-01 | DOING |
| EVT-01 | P2→P4 | typed 下载事件、root 唯一订阅、revision/run/sequence、快照/64批重放和溢出重读已接入；事件故障/长期验收在 P4 | DL-03、FE-01 | DOING |
| HIS-01 | P2c | 一笔记任务一历史、按序结果、作者/账号关联、原任务恢复/重试；note/state 过滤与游标、目录定位、重启可读 | DL-02 | DONE |
| FE-03 | P2 | 账号→解析→详情→下载预览/创建→实时任务→历史全部接真实绑定；原生视觉/交互留 QA-02 | PAR-01、DL-03、EVT-01、HIS-01 | DONE |
| DL-04 | P3→P4 | 全部编码/scene/流、自选/筛选、LivePhoto/metadata/raw、模板和版本化预设已实现；KeepBoth/代理/限速等剩余矩阵见04 | DL-01、PAR-04 | DOING |
| DL-05 | P4 | 备用 URL/总预算、基础 journal/提交中断恢复已实现；Retry-After/URL 刷新、Range/分段和全面故障验收待完成 | DL-03、DL-04 | DOING |
| HIS-02 | P4 | 同快照/同根逐项覆盖、缺文件补下、强制重下和 note/path claim 已实现；跨快照 strong/weak、AnyValidCopy/文件有效性索引待完成 | HIS-01、DL-04、DL-05 | DOING |
| FE-04 | P3→P4 | 批量/用户及结果、来源账号、全部候选/自选/筛选、模板/预设和勾选批量下载已接入；高级历史/恢复配置在 P4 | FE-03、ACC-03、PAR-04、DL-04、HIS-02 | DOING |
| QA-01 | P4 | 笔记并发上限/笔记内串行/历史单位与补缺，存储/故障注入/断点/覆盖/取消回归及资源循环测试 | DB-03、DL-05、HIS-02、EVT-01 | TODO |
| FE-05 | P5 | 大列表虚拟化/懒加载包检查/体验/键盘/主题/长时间任务性能；页面切换无重复事件 | FE-02、FE-04、QA-01 | TODO |
| QA-02 | P5 | Windows build/package/安装目录数据权限/干净检出/升级/退出复验、使用文档与版本说明 | ENG-02、FE-05、QA-01 | TODO |

跨阶段任务不一次标 DONE。每项证据明确列子范围，例如 DL-03 的基础 pool/取消通过后仍 DOING，直到公平/限速/退避测试也通过。

依赖表中的跨阶段任务以当前闭环需要的子范围通过验收为就绪条件。例如 P2 的 ACC-01 需要 DB-02 的账户表/查询，P2 的 DL-02 需要 DL-01 的默认 Best 规划器；不要求等 P3 所有配置完成后才做 P2。每次证据记录注明依赖子范围，避免用一个大任务状态隐藏实际就绪程度。

## 第一批实现顺序

1. ENG-01：把 Wails 演示整理为薄入口，建立 runtime 与桥接目录；不先铺六个空业务页面。
2. ENG-02/03 + FE-01/02 基础：提交可复现构建配置，锁定最新稳定组件/路由，建立懒加载 shell 与主题。
3. DB-01 + LIFE-01 基础：先验证迁移与生命周期，再扩展账户/笔记/下载闭环所需 DB-02 子集。
4. ACC-01/02 + PAR-01：账号验证和单条笔记完整解析；沿用现有 fixture 和 CLI 校验。
5. DL-01/02/03 基础 + EVT-01 + HIS-01：单笔记内下载项串行闭环、笔记并发、汇总实时进度、一笔记一历史。
6. FE-03 验收 P2；提供可运行 desktopcheck CLI，使 UI 之外也能测试，之后依表推进批量/高级能力。

desktopcheck 计划提供独立子命令：`db`（临时库/迁移）、`parse -note-file`（离线 fixture）、`download -fixture-server`（本地模拟下载）、`inspect -task`（状态/manifest）。真实 Cookie 请求仅由用户显式运行指定子命令，并保存受控原始响应；自动测试不访问小红书。不替代既有 xhsapitest。

## 验收证据记录模板

每次实施追加一条，不建立散乱的个人进度文件：

```text
日期：YYYY-MM-DD
任务：ID / 子范围
状态：DOING → VERIFY → DONE（或仍 DOING）
变更：关键文件/接口/迁移编号
验证：命令、场景、通过/失败、结果文件位置
提交：commit hash / 未提交
限制：已知问题与尚未实现的子项
下一步：下一个任务 ID
```

## 当前记录

| 日期 | 任务 | 事实与证据 | 提交 |
| --- | --- | --- | --- |
| 2026-10-03 | PLAN-01 | 核对 Wails beta.27 模板、xhsapi 详情/分页/媒体类型、API 内存式传输；查询 Ant Design MCP changelog/ConfigProvider/Table；建立本文档组和需求/阶段映射。相对链接、UTF-8 与代码块成对检查通过；仅新增 docs，无依赖安装、业务代码变更或 XHS 网络请求 | 纳入本次 P0 计划提交 |
| 2026-10-03 | PLAN-01 修订 | 用户明确下载任务与历史按单笔记管理、笔记内多个项串行、并发为同时执行的笔记数。同步架构、schema、接口、UI、调度/恢复与验收；P0 计划阶段提交标题：`docs(desktop): plan note-based download tasks and history` | 本次计划阶段提交，hash 在后续记录引用 |
| 2026-10-04 | P1 / ENG-01～03、DB-01、FE-01，LIFE-01/FE-02 基础 | 薄 Wails 入口、统一 Runtime、SQLite 单写/读池、集中 SQL/迁移/备份/设置 CAS、系统/明暗主题、懒加载工作空间/设置、原生目录选择及 desktopcheck。`go test ./...`、`go vet ./...`、前端 6 测试/typecheck/lint/build、`wails3 build` 均通过；真实 npm runtime 通过本地 Wails 服务读到重启前设置并正常 Quit。100 次 Runtime 关闭、取消联动与失败回滚已覆盖。原生工具连接及浏览器环境不可用，未验证原生视觉/窗口交互；不将其标为通过。未请求小红书 | P1 命名提交：`feat(desktop): establish application foundation` |
| 2026-10-04 | P1 提交 | 工程基础已独立提交，工作区清理；不修改现有 xhs/xhsapi 算法与 CLI 常量 | `42c73d7` |
| 2026-10-04 | P2a / ACC-01、ACC-02 校验子范围 | 迁移 0002/accounts 集中查询；Windows DPAPI + 每账号 entropy；添加/改名/换 Cookie/默认/禁用/软删除清凭据；手动 GetMe（20s context/现有15s传输）、版本守卫拒绝旧响应、普通 DTO 无原文；账号懒加载页面接实际绑定。存储/DPAPI/Runtime/CLI 相关测试及前端 typecheck/lint/build 通过，无真实 XHS 请求。会话复用及账号级取消尚未完成，ACC-02 保持 DOING | P2a 命名提交：`feat(desktop): manage encrypted account cookies` |
| 2026-10-04 | P2a 提交 | 多账号 Cookie 配置已独立提交 | `eaf12cc` |
| 2026-10-04 | P2b / PAR-01、ACC-02；DB-02/FE-03 子范围，负责人 Codex | 迁移 0003：作者/笔记投影、不可变全媒体快照、解析作业；集中 notes/parsing SQL，完成/取消事务守卫及账号版本守卫；root 持有 2 个解析 worker + 32 个等待槽，45s 作业超时，重启/退出标 Interrupted。版本化 lease 共用 GetMe/详情，旧请求取消并等最后引用释放后关闭，缓存命中不重复解密。前端懒加载解析/笔记库/详情，视频动态流/图片全部 Scene/LivePhoto 表、快照切换、按需原文。CLI parse/inspect 离线入库与重启查询。6 项新增离线检查及前端 lint/typecheck/生产构建、Windows `wails3 build` 通过；样本全部媒体/原文/警告保留，取消后迟到提交回滚。无真实 XHS 请求。下载、批量/用户解析、访问参数加密持久化和事件汇聚尚未实现 | P2b 命名提交：`feat(desktop): persist parsed notes and media snapshots` |
| 2026-10-04 | P2b 提交 | 笔记解析与快照已独立提交 | `76043e8` |
| 2026-10-04 | 数据目录修正提交 | 应用固定可执行文件旁 data，下载默认 data/downloads，WebView data/webview，设置页恢复默认 | `0d8f0f3` |
| 2026-10-05 | P3a 提交 | 批量/用户发现与持久恢复已独立提交 | `21f6d78` |
| 2026-10-05 | P3a / PAR-02～04、ACC-03/DB-02/FE-04 子范围，负责人 Codex | 迁移 0005、集中 parse_groups SQL；批量/用户作业、来源与项及来源页码、加密访问上下文；游标/发现项事务，状态/账号版本守卫；完整详情补全/筛选/缓存/raw、固定/按来源分配账号和全局/每账号 API 配额；解析三入口及结果页。4项离线检查（去重/来源/失败项重试、用户两页/各自token、暂停重启恢复游标、限额/raw）和 typecheck/lint/Windows 构建通过；CLI collect fixture 3条笔记2页成功，无真实XHS请求。仍待全部候选下载、批量下载配置/预设、统一解析事件与自动账号冷却策略 | P3a 提交：`feat(desktop): collect batch and user notes durably` |
| 2026-10-04 | P2c 提交 | 下载任务、实时进度及历史已独立提交 | `003ec53` |
| 2026-10-04 | P2c / DL-02、HIS-01、FE-03；DL-01/03/05、EVT-01、HIS-02、DB-02/LIFE-01 子范围，负责人 Codex | 迁移 0004，集中并缓存 downloads SQL；Best planner/配置/预览；有界笔记并发、note/path claim、项串行；流式/校验/安全替换/journal；暂停/取消/原任务恢复/失败项重试；逐项真实文件过滤；typed 合并事件/前端root订阅与重同步；任务/历史懒加载页面和目录定位；数据目录独占锁。5 项关键新增离线检查（并发/串行/历史与缺文件、暂停恢复取消、rename后DB未提交恢复、备用/覆盖/拒绝错误页、锁释放）通过，前端 typecheck/lint/生产构建及 Windows `wails3 build` 通过。CLI本机服务器完成视频3项、LivePhoto18项、图文3项；未访问真实小红书。每一任务一历史，恢复不重复创建。高级选择/批量、断点/限速/刷新及跨快照身份留 P3/P4，原生交互留 QA-02 | P2c 命名提交：`feat(desktop): download note tasks with progress and history` |

## 设计变更日志

| 日期 | 决定 | 影响 |
| --- | --- | --- |
| 2026-10-05 | P3b 下载选择与批次按现有 Config v1 兼容扩展，批次不成为并发单位 | 迁移0006；候选内容+snapshot生成ID、全量动态选择、静态/动态关联、模板保留ID、通用预设、200笔记/64MiB有界计划/原子建批；4项新增离线检查（动态候选及重复URL、快照自选/scene别名、命名、批次幂等/原子性/预设/配对清单）及前端 typecheck/lint、Windows构建通过，CLI全部模式成功；无真实XHS请求。纳入 `feat(desktop): select all media and create note download batches` 提交 |
| 2026-10-04 | 用户要求程序数据统一放可执行文件旁 data，未设置下载目录时使用 data/downloads | 覆盖原 AppData/开发正式分目录方案；应用禁用环境变量数据目录覆盖，WebView 路径一并固定到 data/webview。设置页保留目录/并发/主题，新增恢复默认；空目录后端解析到实际默认。旧数据不自动迁移/删除。CLI/检查仅显式使用隔离目录。路径/后端回退、设置页 3 项检查、前端 lint/typecheck/构建及 Windows `wails3 build` 通过，纳入 `fix(desktop): keep application data beside executable` 提交 |
| 2026-10-03 | 应用 enum int8、时间戳毫秒、开放上游值保留字符串 | schema/DTO/适配一致；不破坏未知 codec/scene 与既有签名参数 |
| 2026-10-03 | SQL 与迁移集中 storage/sql，模块通过 typed ports 访问 | 业务/bridge/worker 不散布 SQL；方便审查与查询性能验证 |
| 2026-10-03 | 下载独立 streaming 适配；默认安全覆盖；逐资产历史过滤 | 大文件有界内存、保留旧文件、不同规格/LivePhoto 部分结果可补缺 |
| 2026-10-03 | root 持有任务，页面路由懒加载、唯一事件订阅 | 页面切换不取消后台任务、不增监听；重启/重载可同步状态 |
| 2026-10-03 | 用户修正：一笔记一下载任务/历史，笔记并发、下载项串行 | 移除 TaskNote 中间层与文件并发配置；batch 仅分组，历史增加项明细，补缺仍核对逐资产有效文件；每阶段验收后立即命名提交 |
| 2026-10-04 | P1 版本锁定与验证边界 | AntD 6.6.5、React 19.3.0、Router 8.4.0、SQLite 1.60.1；npm runtime 只发布到 beta.26，与 SDK/CLI beta.27 的生成类型及服务调用验证通过。共享 UI chunk 约 520 kB minified，首屏合计约 288 kB gzip；保留构建提示，后续性能阶段处理。不反复尝试不可用的 UI 工具，完成必要检查即提交并推进业务 |
| 2026-10-04 | P2c 当前历史用例随下载模块交付；媒体 HTTP 与文件暂共用 streaming executor port | 历史结算必须与任务/文件同事务，基础查询复用 Task/Item DTO；更丰富查询/独立文件能力在后续拆小接口，不建立占位模块。新增明确源码例外覆盖全局 downloads/ 忽略规则，生成下载文件继续忽略 |

## 搜索工作区扩展

2026-10-07：搜索笔记工作区主要闭环已实现，真实平台与原生视觉验收为 VERIFY。设计见 [11-search-workspace.md](11-search-workspace.md)。新增轻量搜索卡片解析和搜索模块，账号/凭据绑定的有界会话、逐页去重、取消/重试、选中项访问参数内部转交持久解析作业；新增 `/search` 和导航，类型/排序/时间/范围筛选、跨页多选、抽屉预览与批量下载、部分失败重试和页面返回恢复。复用既有下载配置与任务，没有自动下载全部搜索结果。

验证：`go test ./...`、相关 `go vet`、`pnpm check`、前端13文件49项测试和生产构建通过；抽屉按需加载调整后8项搜索交互复验通过。`go build -tags production -ldflags "-H windowsgui" -o "bin/xhs-desktop.exe" .` 通过。首轮全量测试中既有本地TLS测试出现连接重置，单项与随后全量复验通过，未改传输或该测试。未提交；未启动Node验收服务，未发起真实XHS请求，原生明暗布局与在线响应留手工验收。

2026-10-08：搜索改为上一页/下一页/当前页码，仅显示本页，跨页选择保留且下载使用所有已选ID。后端复用新加入的`internal/cachex`，会话8项/页面400项FIFO，账号/凭据/规范化条件/请求身份摘要key与页码key，统一30分钟绝对截止时间；淘汰/失效清关联页面、关闭Janitor。新增`CacheStats`与结构化Debug日志，界面按需显示缓存来源/命中率/淘汰/请求耗时，前端本地命中单独计数。Go全量测试、相关vet、前端13文件55项测试、check与生产构建通过，Windows程序重新编译交付；未提交、未发起真实平台请求，原生视觉留手工。

2026-10-08：用户空间发布/收藏闭环与设置页改版已实现，在线与原生验收为 VERIFY。新增userspace模块、UserService/CacheService、发布/收藏轻量解码、可空总数、FIFO资料64项与共用8会话/400页，固定30分钟、凭据版本校验、游标防重复/失败不推进、同页并发合并、在途淘汰防回填。新增`/users`、侧栏与作者入口，独立标签页上下文、传统分页、跨页选择和复用持久解析/预览/下载。设置页四类卡片，完整缓存指标集中到设置页，业务页诊断按钮跳转定位；手动刷新失败保留采样，不影响设置保存。不同用户分别恢复滚动，刷新不提交未确认草稿。Go全量测试、相关vet、前端14文件69项测试、check与生产构建通过，`bin/xhs-desktop.exe`重新构建。未提交、未读取真实Cookie或执行平台请求、未启动额外验收服务。详见 [12-user-space-and-cache-settings.md](12-user-space-and-cache-settings.md)。

## 抖音平台接入规划

2026-11-13：新增 [抖音平台接入实施计划与进度](16-douyin-integration-plan.md)，已完成主体代码与离线闭环，8/12 个任务 DONE、4 个 VERIFY（真实搜索响应、原生操作与实网总验收）。基于 `internal/platform/douyin` 及桌面现有接口盘点，按作品闭环、作者闭环、搜索与交付三个阶段推进；包含账号会话、长短链、视频/图文/实况素材、共享下载与封面、用户发布列表及后台采集、综合作品搜索。明确裸 ID 歧义、跨平台同 ID 保护、搜索游标与真实平台提交等接入约束。逐项清单、状态和验证证据以该文档为准；本轮已实现抖音账号、长短链、作品媒体转换、用户发布列表与后台采集、综合作品搜索、下载 Header/封面策略和三平台 UI；追加迁移 0012 修正下载任务的平台归属。Go 全量 test/vet、前端 check/build、三类媒体默认/全部候选下载与重启历史通过。前端全量 147/148 通过，剩余 1 项为已记录的下载视图切换超时，未扩展修复。真实平台与原生验收保留 VERIFY，详见实施记录。

## 全应用体验重构规划

2026-10-08：新增全应用体验重构规划，状态为 PLAN，未开始实施。用户确认首页“指标与入口优先”。范围包括全宽TitleBar/Logo另行、所有作者入口与返回恢复、指定页面重复标题和无用按钮移除、笔记库全量筛选、下载任务/历史、真实首页指标及快捷入口、设置卡片等高和缓存可视化。设计见 [13-desktop-ux-reconstruction-plan.md](13-desktop-ux-reconstruction-plan.md)，逐步实施/接口/验收见 [14-desktop-ux-implementation.md](14-desktop-ux-implementation.md)；后续开发按UX-00至UX-08推进，当前仅文档交付。

2026-10-08后续：按用户开发指令完成主体实现。UX-01全宽TitleBar与有界应用历史、全局用户输入、重复标题/按钮移除；UX-02统一作者入口和task/file/选择恢复；UX-03本地筛选/facets/当前快照批量核对、下载分组与ApplyBatch、WorkspaceService；UX-04库传统分页和全库搜索；UX-05待处理队列/批量动作/完成时间历史分页；UX-06真实首页指标和快捷入口；UX-07等高设置/缓存容量与命中分层/dirty导航保护。Go全量与相关vet、前端18文件85项测试、check/build通过；Windows正式程序重建。机械UI检测未报告问题，原生明暗/缩放/拖窗/实际像素仍为VERIFY。无额外验收服务、真实平台请求或git提交。实际实施与差异见14文末。

2026-10-08下载页深化：用户确认实时监控/快速处理优先。完成常显速度趋势/采样交互、待处理互斥分类条形图与URL筛选联动、吸顶工具区、紧凑任务列、已加载全选及部分失败恢复；状态成员实时更新。全局滚动条统一10px轨道、明暗语义色与系统高对比度回退，滑块对比度3:1以上。前端90项全量测试、最终下载15项复验、check/build通过；离线Edge样例明暗/窄窗口截图已检查，原生仍VERIFY。运行中的旧程序保留，新版构建到`bin/xhs-desktop-next.exe`。详情见14第4节。

2026-10-08下载页重新定向：按用户最新要求取消图表主导方案，下载任务改为宽卡与紧凑卡组合，关键指标仅保留总速度/下载中数量。预览Drawer重排为大媒体区、文件导航及常驻任务动作；补齐文件搜索、预览方向键及加载恢复。TitleBar右侧12px留白，暗色主画布OLED纯黑、容器中性近黑。20文件93项前端测试、check/build及Windows构建通过，主程序与next同步更新；合成样例截图已检查，原生交互仍VERIFY。详情见14第5节。

2026-10-08下载视图精简：移除任务范围栏与重复范围名称，默认全部任务；新增List/Grid切换，默认横向紧凑List卡片，Grid进一步缩小。返回恢复布局，切换保留查询缓存、选择和搜索。20文件93项测试及check/build通过，明暗/窄窗口离线样例无卡片内部横向溢出，主程序与next同步构建。详情见14第6节。

2026-10-08下载统一：根据最新要求移除可见List/Grid文字，使用图标/Tooltip；选择按钮增加激活态和数量反馈。独立下载历史及导航移除，旧地址重定向到统一任务页，首页入口同步。仅保留全部/下载中/已完成Tab，新增后端ongoing/finished分组和facets；已完成包含失败/部分完成/取消并按结束时间分页，历史存储/API继续保留。Go全量/相关vet、前端21文件96项、check/build通过，离线截图已检查，主程序与next构建。详情见14第7节。

2026-10-08悬浮指标：用户要求右下角下载指标卡片，移除第一栏速度。完成4项实时指标与60秒趋势、收起恢复、断线不补零、预览/弹窗避让及窄/矮窗口页尾布局；预留底部滚动空间。前端21文件98项在maxWorkers=2下通过，check/build及离线截图检查通过。当前主程序运行，最新构建输出next，未覆盖运行文件。详情见14第8节。

2026-10-08下载分页：去掉条数/已加载文案及加载更多，使用动态页码分页器；默认20条，可选50/100，按筛选真实总数直接跳页，当前页显示与跨页选择分离，支持缓存回看、页码恢复、失败重试、总数减少及旧响应隔离。后端可选page保持游标兼容，无表迁移。Go全量/相关vet、前端21文件104项（双进程/10秒时限）、check/build通过，主程序与next构建。离线明暗/窄窗口分页截图已检查，原生交互仍VERIFY。详情见14第9节。

2026-11-13平台 SDK 归并：完成 `internal/platform/{xhs,douyin,ks}` 内部 SDK 入口，小红书底层保留在 `xhs/core`，快手签名保留在 `ks/sign`；系统路径、DPAPI、数据锁及文件管理迁至 `internal/system`，巨量 IP SDK 独立到 `internal/proxy/juliangip`。保留根 `go.mod`、平台编号、持久化格式、账号加密标识与各平台传输/关闭语义。搜索使用消费方 `FetchOptions`，用户主页解析经 `userspace.Fetcher.ResolveUser` 交给 Router，业务生产代码不再引用 SDK；新增依赖方向约束、真实 SDK 搜索请求参数和作者访问上下文回归测试。同步 CLI 默认样本、嵌入资源、生成器、SDK 文档和 Wails Profile 绑定路径。与改名基线比对，72 个 SDK 生产 Go 文件的非导入字符串及 9 份 JSON 资源/夹具逐字节保持一致。`go test ./...`、`go vet ./...`、`pnpm check`、前端生产构建与 Windows 生产构建通过；离线作者收集 3 条完成/0 失败，三类媒体下载及持久历史均完成。前端全量 30 文件、145 项中 141 项通过，下载页 4 项失败；重构前独立检出的下载页 19 项也有 4 项失败，包含 3 个相同用例，另一个视图切换失败在此前改名阶段已出现。本轮未修改下载页交互或测试。程序输出为 `bin/linkharbor.exe`；无数据库迁移、无真实平台请求。SDK 使用与职责见 [平台 SDK](../internal/platform/README.md)。
