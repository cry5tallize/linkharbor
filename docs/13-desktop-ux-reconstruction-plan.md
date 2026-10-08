# 桌面应用体验重构总方案

日期：2026-10-08。状态：IMPLEMENTED，主体代码及离线回归已完成，原生视觉/窗口交互为VERIFY。本文保留规划依据，实际文件、差异及交付证据见14实施记录。

执行顺序及逐步交付要求见 [14-desktop-ux-implementation.md](14-desktop-ux-implementation.md)。本方案是本轮页面布局和交互的目标；既有下载、解析、用户空间、缓存业务约束继续有效。

## 1. 产品任务与设计决策

本产品是用户反复操作的本地笔记整理工具，使用场景是：找到笔记或作者、解析媒体、选择下载、查看保存结果、处理失败，并在页面之间继续工作。设计模式采用 Operate：美观来自明确的层次、稳定的尺寸、干净的密度和可预测的反馈，而不是大标题、宣传文案或装饰性卡片。

用户已确认：**首页以“指标与入口优先”**。首屏先显示真实业务指标和快捷跳转，然后是最近笔记、当前任务及待处理项；不把首页做成欢迎宣传页。

本轮必须实现的结果：

1. TitleBar 横跨窗口最上方整行，左侧没有侧栏宽度的缺口；Logo 位于下面的侧栏品牌行。
2. 用户看到作者头像、昵称或作者字段，就能直接进入应用内用户空间；返回时继续原工作。
3. 解析、搜索、用户空间、笔记库、下载任务、下载历史没有重复的内容区大页面标题。
4. 下载任务去掉“添加下载/添加任务”，历史去掉“下载任务”，笔记库去掉“解析笔记”等常驻跨页按钮。
5. 笔记库能够可信地搜索本地全部笔记，而不是只搜索已经加载的记录；任务页优先帮助监控和处理任务。
6. 首页指标真实、可点击、与目标页面过滤口径一致；快捷入口无需进入额外介绍页。
7. 设置同排卡片等高，缓存指标先能读懂，再按需看细节；保留可靠的保存和指标采样行为。

## 2. 已核对的现状与根因

以下是当前实现事实，不是推测，也不代表已有功能需要重写。

| 问题 | 当前实现 | 根因/实施含义 |
| --- | --- | --- |
| TitleBar 左边缺一段 | `AppShell.tsx` 最外层先放 Sider，TitleBar 位于右侧嵌套 Layout | 需要改外壳树结构，而不是加宽 Header 或负 margin |
| 弹层遮挡问题已经修过 | `window-chrome.ts` 统一56px高度，TitleBar高层级；ThemeProvider预留弹层顶部 | 重构必须继承，不能换布局后复发 |
| 用户空间标题不正确 | AppShell路径识别含 `/users`，标题映射缺 `/users` | 路由标题和导航元数据应集中定义 |
| 进入用户空间不一致 | 搜索卡片、详情、预览已有入口；解析结果卡片、笔记库作者、下载记录作者仍是普通文本 | 统一作者组件和跳转规则，覆盖所有已知作者位置 |
| 内容区大标题重复 | `PageHeading`在多个业务页重复显示侧栏和TitleBar已提供的页面名称 | 去除页面名称块，保留真实笔记标题、用户昵称和功能分组 |
| 笔记库搜索不完整 | `ListInput`只有游标和limit；前端对已加载rows过滤 | 后端筛选、稳定排序、总数及选择快照重校验是改版前提 |
| 下载页首屏效率低 | `TaskList`顶部标题+跨页按钮+指标+筛选 | 紧凑监控行与筛选承担顶部功能，不再占一块页面标题 |
| 队列和历史职责模糊 | downloads/list查所有任务；history查历史表，前端按taskTime重新排日期 | 明确待处理/全部范围；历史显示、查询游标必须同一时间口径 |
| 首页不是工作概览 | welcome/route只有大标语、解析跳转、目录/并发/主题偏好卡片 | 需要新的只读统计接口，不用列表第一页长度充当全局总量 |
| 设置卡片不对齐 | settings-grid使用`align-items:start`，外观只有短控件，下载表单较长 | 同排stretch和合理内容组织；不靠硬编码固定高度截断表单 |
| 设置样式有旧规则干扰 | global.css仍有`.settings-card { margin-top:20px }`，另有workspace/user-settings规则 | 有针对性地清理设置页旧样式，避免只加覆盖规则 |
| 缓存不好扫读 | 一个Card内两张表、Descriptions、斜杠计数反复列策略与TTL | 概览/占用/请求/诊断分层，指标名称直接表达含义 |

现有数据链路：SQLite投影 -> 模块Service -> Wails桥接 -> 生成契约 -> TanStack Query；下载进度由应用root唯一`DownloadEventSync`同步到`progressStore`。重构沿用这条链路。

## 3. 统一布局与视觉规格

### 3.1 应用层级

```text
window
  TitleBar: [侧栏开关][返回][前进] 页面名称   [拖动留白] [打开用户空间] [-][还原/最大化][关闭]
  WorkspaceBody
    Sidebar: [Logo + XHS Desktop] / 工作区导航 / 下载导航 / 账号与设置
    Content: 当前页工具条 / 数据与操作 / 状态反馈
  Portals: Drawer / Modal / Image Preview，顶部从TitleBar下方开始
```

目标DOM是竖向外层Layout：Header作为第一子节点，横向WorkspaceBody作为第二子节点，后者才包含Sider和Content。TitleBar不得放在右侧Content的父容器里。Logo不复制到TitleBar，品牌行位于侧栏顶部、TitleBar下面。

### 3.2 基本尺寸与层次

| 项目 | 目标规格 |
| --- | --- |
| TitleBar | 保持56px，`flex:none`；全窗口宽度；背景不透明；高度只来自window-chrome |
| 侧栏 | 展开232px、收起76px，位于TitleBar下方；底部账号与设置固定在可见区域 |
| 内容区域 | `min-width:0; min-height:0; overflow:auto`，外壳不产生第二个全局滚动条 |
| 内容边距 | 桌面顶部20px、水平24px、底部24px；宽窗内层最大1440px，不让表单无限拉长 |
| 标题 | TitleBar当前页14px；分组标题14-16px；真实笔记标题18-22px；不使用页面级32px大标题 |
| 正文与数据 | 正文13-14px，辅助12px；等宽数字`tabular-nums`，字距0 |
| 操作尺寸 | 普通按钮36px；标题栏和主要触控目标40-44px；图标按钮有Tooltip和aria-label |
| 间距 | 4/8px网格；功能间16px，独立分组24px；避免同一屏混用多套间距 |
| 卡片 | 设置/真实笔记/独立工具使用6-8px圆角；一般页面分组用无框布局或分隔线 |
| 动效 | 150-200ms颜色/展开反馈；不使用入场编舞；遵守reduced-motion |

沿用系统中文字体、现有Logo资源、Ant Design 6和已有蓝色主操作色。浅色用清楚的中性表面层次，深色用现有token生成；成功绿、异常红、等待/警告色只表达状态。图片主角是实际笔记封面和作者头像。整体不采用渐变背景、大面积主色、浮动装饰或卡片套卡片。

应用支持的重点视口是1280×720、1440×900、1920×1080；还验证窄Content、侧栏展开/收起、Windows缩放125%/150%和文本放大。窄布局通过换行、单列、缩减非关键列解决，不随窗口宽度缩放字号。

## 4. 全宽 TitleBar 与导航体验

### 4.1 操作分工

- 最左从窗口内边距开始放侧栏开关，后接返回/前进；页面名称随路径变化，不留下Logo占据的232px空白。
- 页面名称是TitleBar的紧凑主标题；详情页显示“笔记库 / 笔记详情”，任务抽屉不改成另一个路由大标题。
- 中间连续区域用于拖动窗口。左侧按钮、用户入口、窗口控制均明确`--wails-draggable:no-drag`，可拖动区域双击切换最大化。
- 右侧用户图标打开紧凑的用户链接/ID输入Popover；Enter或明确“打开”进入用户空间。它复用用户空间输入校验，不后台请求联想或自动解析剪贴板。
- 最小化、还原/最大化、关闭靠窗口右边，无位移动画；关闭hover采用既有原生语义色。
- 返回/前进只在当前应用内部有效；初始无历史时禁用，不能退回空白页或外部浏览器历史。

### 4.2 实施方式

提取`TitleBar.tsx`，AppShell负责外壳和滚动，TitleBar负责窗口命令与导航。新增`route-metadata.ts`统一路由名称/侧栏选中/详情标题；沿用React Router HashRouter，不引入第二路由系统。

应用导航历史通过React Router的location key、导航类型和应用内访问记录维护；POP定位已有记录，PUSH截断前进分支，REPLACE不增加历史步数。过滤框的replace更新不制造几十条返回历史。页面reload时若没有可信的应用历史则禁用返回，不猜测可用步数。

路由内容用可访问名称或sr-only h1保留语义；去掉可见大标题不等于删除页面可访问身份。TitleBar标题映射必须覆盖`/users`、`/parse/collections/:id`和`/notes/:id`。

### 4.3 弹层与状态

继续采用`TITLEBAR_HEIGHT`和`zIndexPopupBase + TITLEBAR_Z_INDEX_OFFSET`，所有body Portal预留高度。新WorkspaceBody不得建立限制TitleBar的transform/opacity/低层级stacking context；不要把弹层挂进滚动Content。

跳转页面会关闭当前临时Drawer/Popover；解析/下载任务继续运行。需要保留的抽屉草稿已有状态则复用，未保存设置通过现有保存/撤销语义及新增导航离开提示处理，不静默丢失。原生窗口控制始终可点击；阻塞Modal打开时不让标题栏业务按钮绕过阻塞操作，侧栏开关/返回/前进/用户入口暂禁用，窗口控制不禁用。阻塞状态用小型共享overlay状态登记，在open/afterClose及卸载清理，不扫描DOM猜测；嵌套用计数或唯一token，关闭一个不能解锁另一个。覆盖键盘焦点陷阱与screen reader modal语义的验收，不能仅以z-index证明全部交互可用。

## 5. 从所有作者位置进入用户空间

### 5.1 一致入口

新增共享`AuthorLink`与`user-space-target.ts`。AuthorLink接受`userID/name/avatarURL/accountID/variant`，渲染真实Link，不将头像嵌进另一个整卡button；点击头像和名字均进入同一目标，hover/focus有一致反馈，支持键盘和链接菜单。

| 来源 | 作者/账号数据 | 需要改的文件 |
| --- | --- | --- |
| 搜索结果、用户空间列表 | SearchCard.author_*，当前浏览账号 | shared/components/NoteSummaryCard.tsx |
| 批量解析结果 | CollectionItem.author_*、account_id | features/parsing/Workspace.tsx |
| 单条解析/搜索预览 | note.user、snapshot.account_id | features/parsing/NotePreview.tsx |
| 笔记库网格与列表 | NoteSummary.author_id/name；新增头像和快照账号投影 | features/notes/library-route.tsx、后端notes投影 |
| 笔记详情/快照 | note.user、snapshot.account_id | features/notes/detail-route.tsx |
| 下载任务和历史行 | Task.author_id/name/account_id，头像可缺省 | features/downloads/TaskList.tsx |
| 下载详情、保存媒体预览 | 同一个Task，不额外请求作者资料 | features/downloads/TaskDrawer.tsx、SavedMedia.tsx |
| 首页最近笔记/任务 | 新增轻量DTO中的作者数据 | app/welcome/route.tsx及子组件 |
| 用户主页解析来源 | Source.target_id/user_name/account_id，确认mode为Users | Workspace.tsx来源信息区 |
| 账号管理中用户身份 | account.user_id与该账号ID | features/accounts/route.tsx，就近“查看我的空间”入口 |

全局侧栏“用户空间”继续存在；TitleBar入口负责没有任何作者卡片时手动打开用户。不能仅修改搜索卡片就宣称“任意地方可进入”。

### 5.2 账号与异常规则

路由构造统一使用URLSearchParams：`/users?user=<规范化24位用户ID>&account=<访问账号ID>`。浏览器主页是单独的外链图标，不和默认作者点击混用。

- 有来源账号且仍可用：使用该账号；访问账号不是作者账号，不把author_id当account_id。
- 没有来源账号（离线导入等）：进入用户空间，使用现有默认可用账号；无账号则显示选择/配置入口。
- 明确来源账号已失效/删除：保留目标用户，提示选择访问账号，不静默换身份发请求。
- 没有有效用户ID：显示普通作者文本/占位头像，不生成错误Link，也不通过昵称搜索伪造用户。
- 跳转与日志不包含token；用户主页token和笔记token仍只按现有业务链路使用，不互相替代。

### 5.3 返回继续工作的保证

导航前保存原页面过滤参数、列表游标/已加载查询、滚动位置、选中ID和详情定位。用户空间的资料、发布/收藏页码和选择仍使用现有有界运行期缓存。

笔记库改后端筛选后，选择不能只存当前query.rows，需按note ID有界保存；任务Drawer使用`task`和`file`参数控制，返回后恢复对应记录与媒体位置，参数改变时同步，不只在useState初值读一次。搜索/解析/用户空间已有恢复逻辑复用并回归验证。

## 6. 去掉重复标题后的页面组织

删除的是功能页面名称和无效跨页按钮，保留真实内容名称、状态和必要操作。首屏不再留一个空的PageHeading容器。

| 页面 | 首个内容区 | 操作移动位置 | 明确删除 |
| --- | --- | --- | --- |
| 解析笔记 | 笔记/用户模式、输入框、账号与开始解析 | 已有任务时，新解析/编辑输入进入任务工具条 | 大“解析笔记”及其介绍文案 |
| 搜索笔记 | 关键词+账号+搜索，下一行结构化筛选 | 清空结果、取消请求靠搜索操作；批量工具条靠结果 | 大“搜索笔记” |
| 用户空间 | 用户输入+账号+打开，随后紧凑资料和双标签 | 刷新位于显示用户资料旁，始终刷新当前用户 | 大“用户空间”（包含loading分支） |
| 笔记库 | 搜索+类型+排序+视图切换+批量选择+刷新 | 下载操作靠笔记/选择工具条 | 大“笔记库”和常驻“解析笔记” |
| 下载任务 | 紧凑实时指标+状态筛选+搜索+刷新 | 暂停/恢复/重试靠行，批量动作在选择工具条 | 大“下载任务”和常驻“添加下载/添加任务” |
| 下载历史 | 时间范围+结果状态+搜索+刷新 | 打开目录、媒体预览靠行，重新下载收在更多操作 | 大“下载历史”和常驻“下载任务” |
| 设置/账号 | 直接偏好卡片/账号工具条 | 保存栏/添加账号保留实际命令 | 统一去除重复页面大标题，不删必要功能 |

空状态可保留真正解决“无数据”的一次性入口，例如空笔记库的“开始解析”；它不回到常驻工具条。无下载历史时显示空状态和主页快捷导航，不再出现同名“下载任务”按钮。

搜索和用户空间继续使用上一页/下一页与缓存，不改变为无限加载。解析结果和本地笔记/历史分页按各自查询能力处理；不能用同一分页组件假装游标支持随机跳页。

## 7. 笔记库：找到内容，然后决定下载

### 7.1 布局

```text
[搜索笔记/作者/ID................] [全部 图文 视频 实况] [最近解析 v] [网格/列表] [选择] [刷新]
匹配 N 条                              [有筛选时可单独清除]
[选择时：全选本页  已选N条  清除选择                         下载所选]
真实笔记网格 或 紧凑列表
[上一页] 第N页 [下一页]      本页M条 / 匹配总数N条
```

采用50条本地游标页与前端已加载页回看，不提供尚未获取页面的跳页。首屏默认网格，封面约4:5固定比例、两行标题、作者入口、媒体标识和低强调下载图标；列表行显示小封面、标题/作者、媒体类型/数量、解析时间和下载入口。Hover不改变列宽/行高。

### 7.2 必需数据改动

`notes.ListInput`新增`search/author_id/kind/live_filter/sort`；kind沿用notes.Kind，live_filter新增notes.LibraryLiveFilter int8（Any=0、Only=1、Exclude=2），不能从parsing导入LiveFilter造成notes/parsing循环依赖。sort新增notes.Sort int8（默认0归一为最近解析、最近解析1、最近发布2）。查询key包含全部条件，输入使用约250ms debounce，换条件从第一页开始。

`notes.Page`新增过滤结果`total`、过滤条件下的分类facet计数和稳定cursor字段。总数是SQLite本地全量精确数量，不从加载记录推算。分类facet应用搜索/作者条件，但不应用当前kind/live分类，避免“视频”标签因为当前图文筛选变成0。LivePhoto与视频/图文可重叠，不将facet相加当总数。

时间排序使用 `(sort_at_ms,note_id)`，最近解析取fetched_at_ms，最近发布取published_at_ms并明确NULL放末尾的归一化规则；查询和游标必须使用相同表达式。同毫秒不同ID的边界测试必做。

SQL仍在`internal/storage/sql/queries/notes/`，读事务内获得items/total/facets；title、author name、note ID搜索沿用参数化`instr(lower(...),lower(?))`语义。先有界分页和查询计划验证，不未经测量引入全文搜索依赖。

Summary新增`author_avatar`及`account_id`，从authors和current_snapshot的联表得到，不为每个卡片单独GetSnapshot。`notes.Project`与列表Scan、生成契约同步，离线账号为空合法。

### 7.3 选择与下载

- 选择模式是显式开关；下载按钮单条可用，选中后显示明确的选择数，不隐藏在菜单里。
- 全选仅当前页，筛选/切视图/翻页不丢选择；上限200条，明确总选中数和当前页选中数。
- ID为选择身份，打开下载前通过新增批量Summary解析接口核对当前快照，最多200个ID一次读取；不在跨查询时保留已过期snapshot假装最新。
- 被删/快照不可用的条目从准备结果中明确列出；可用项仍按用户确认的集合下载，不静默替换或加入未选内容。
- 清除筛选和取消选择是不同操作；取消选择清空，清除筛选保留选择。
- 返回用户空间之前的库视图时，恢复query、页码、滚动和选择；刷新数据导致游标变化时明确重置页面，选择ID保留且重新校验。

## 8. 下载任务与历史：监控和处理结果

### 8.1 下载任务

首行展示总速度、下载中、排队和连接状态，整行高度稳定约48px；速度趋势按需展开，继续复用progressStore，不新建下载监听。下一行状态分组、全局搜索和高级筛选，右侧刷新；队列是主体。

默认状态分组为“待处理”，包括Queued/Resolving/Running/WaitingRetry/Paused/Interrupted/Failed/Partial，不混入大量Succeeded。其余筛选为“进行中”“暂停”“需处理”“全部”；高级筛选保留精确原状态。新增`downloads.ListInput.group`具名int8分组枚举，Unknown=0保持旧API语义；state非Unknown时精确状态优先，UI避免同时展示互相矛盾的分组。

分类数量是后端全量facet，不是progressStore里的近期128条历史长度。此版本不跨页按状态重排列表，保持稳定的created_at_ms/id游标；分组由过滤实现，避免任务状态变化时条目不停跳位置。队列中的完成行先就地显示完成，防抖刷新后从待处理结果移除；在“全部”仍可找到，不以自动跳页打断用户。

每行区域固定为：封面 / 标题与作者、当前状态及错误 / 成功与跳过数量、当前项进度和速度 / 主动作与更多。进度继续只计算真正成功/跳过项；未知文件大小显示不确定状态，不生成虚假百分比或整条任务ETA。

主动作由状态决定：进行中暂停、Paused/Interrupted恢复、Failed/Partial重试、成功打开目录。更多菜单保留取消、详情、笔记详情和用户空间。操作只禁用该行在途动作，不让一个任务暂停使所有任务按钮都不可用。

状态分组只是查询能力，不代表每种状态都支持每个命令。UI与批量命令先核对现有Stop/Resume及存储guard：Queued/Running的暂停是既有能力，Resolving/WaitingRetry只有在现有状态机明确允许时才显示暂停；否则显示等待状态与详情，不为UI擅自改下载状态转换。

支持有界多选批量暂停/恢复/重试：每次最多200个明确ID，选择工具条展示各命令符合条件的数量；后端逐任务调用既有状态机，不写SQL绕过；返回逐项结果，部分失败保留未成功项，重复请求幂等。此轮不增加“全部取消”高风险按钮。

### 8.2 下载历史

时间/结果/关键词都是后端筛选，常用时间范围直接可见；“更多”放note ID、author ID和batch ID。筛选标签可以单独清除，记录列表不因输入debounce闪空。

记录一行一笔记下载尝试：封面、标题/作者、时间、成功/跳过/失败文件数、大小和主动作。日期分组仍保留，缩略图默认最多3个加“+N”，详情才加载更完整的预览；少量文件不需多次打开抽屉。

历史分页当前按h.started_at_ms，但显示分组按finished/started/created；本轮统一为`history_at_ms = COALESCE(finished_at_ms, h.started_at_ms, created_at_ms)`，显示、ORDER BY、时间筛选与cursor完全一致。同时ID作tie-breaker；首页“今日完成”仍专门按finished_at_ms和Succeeded统计，不与“历史记录数”混用。

“重试未完成项”与“重新下载”保持区分：前者恢复原任务，后者新建任务并预览配置。打开文件夹失败、文件已移动和旧记录无完整预览均提供就近反馈，不把缺失文件误报为无记录。

TaskDrawer的标题下提供紧凑作者链接；task/file路由状态控制抽屉，刷新或返回能恢复。必须测试点作者不误触预览、批量选择或任务控制。

## 9. 首页：指标与快捷入口优先

### 9.1 首屏结构

```text
[本地笔记 N]     [进行中任务 N]     [需处理下载 N]     [今日完成 N]  [采样时间/刷新]
[解析链接] [搜索笔记] [打开用户空间]                             [默认账号状态]

最近笔记（真实封面，最多4项）             当前任务/待处理（最多5项）
可进入详情、作者空间、下载                可进入具体任务、原解析作业、账号处理

最近完成（最多3项，可预览或打开文件夹）    [缓存状态入口 -> 设置缓存]
```

四个指标使用同一个无框网格带，数值22-26px、标签12-13px；整项为真实链接，hover只变色。快捷入口是清楚的icon+命令，同等可用但不四个primary按钮争注意力。最近笔记是实际重复笔记条目，不做装饰卡片。工作分组不套Card壳，优先使用标题、小数量与细分隔线。

当前与待处理项按状态和更新时间展示，但首页仍是指标/入口优先；有错误时用一个紧凑状态提示，不突然把整页改成警报屏。无数据时保留四个真实0值和可用入口；无账号只禁用需要平台身份的提交动作，笔记库、历史和设置可用。

### 9.2 指标口径与点击目标

| 指标 | 权威来源/口径 | 点击 |
| --- | --- | --- |
| 本地笔记 | notes表distinct note_id总数；不是快照数 | `/notes`清除旧搜索筛选 |
| 进行中任务 | Queued+Resolving+Running+WaitingRetry的下载任务数 | `/downloads?group=active` |
| 需处理下载 | Failed+Partial+Interrupted的下载任务数，不把暂停视为错误 | `/downloads?group=attention` |
| 今日完成 | 本地日界内finished_at_ms且当前Succeeded的任务数，按下载尝试计 | `/history?state=<Succeeded>&since=<日开始>&until=<次日开始>` |
| 默认账号状态 | accounts数据，身份有效性沿用统一可用规则 | `/accounts`定位默认账号 |
| 实时速度 | progressStore.metrics.speed、connected | 下载任务实时指标 |

不默认展示“节省请求”“全部下载体积”“节省时间”，因为目前没有可靠全生命周期数据或去重口径。快照数、文件数、网络传输量也不混成“笔记数”。近期列表必须标明“最近”，不将它的长度当指标。

### 9.3 新增只读数据能力

新增`internal/modules/workspace`只读概览模块和`bridge.WorkspaceService.Snapshot`，Runtime按既有beginCommand生命周期暴露。页面不是Bootstrap附带的大统计请求，首屏启动不拖着全库扫描。

输入`day_start_ms/day_end_ms`用Unix毫秒，由前端按本地日历计算；日界必须下个本地午夜，不以固定86400000处理夏令时。后端验证范围和大小，QueryKey含日界；跨午夜、时区变化、恢复窗口重新采样。

返回设计：

| DTO块 | 内容与边界 |
| --- | --- |
| sample | sampled_at_ms、day_start_ms、day_end_ms |
| counts | note_total、download_active、download_attention、download_today_succeeded、parse_active；均int64，parse_active供刷新条件不占四指标首行 |
| recent_notes | 最多4个Summary，含作者、头像、快照ID与账号投影 |
| task_highlights | 最多5个轻量任务（ID、kind枚举、状态、标题、作者、时间、可执行跳转）；包含需要继续的解析作业，避免全量ListCollections |
| recent_completed | 最多3个已完成下载轻量摘要，只读已有预览摘要，不探测全部文件 |

task_highlights的kind区分Download/ParseGroup/LegacyParse三种具名int8类型；状态字段分别使用download_state/collection_state/parse_state，按kind只使用对应字段，不把不同枚举的数字当同一种状态。解析摘要保留group/job ID及完成/失败数量，点击直接到原作业，不把作业来源输入或访问token交给首页。parse_active从数据库独立计数，不能从最多5条高亮任务推断，否则隐藏在第6条的活动解析会停止刷新。

SQL在`storage/sql/queries/workspace/`，只读事务统一采样counts与列表，有界SELECT，不解析所有pretty/raw JSON、加密输入或Cookie。统计不访问XHS、媒体或磁盘扫描。开始时不增加持久统计表，只有查询性能证据表明必要才新增索引迁移。

刷新策略：进入首页读取，手动刷新；唯一DownloadEventSync中的结构/完成变化防抖invalidate`['workspace']`，字节进度只更新实时速度而不每200ms读数据库。首页可见且存在活动解析时5秒补偿刷新，隐藏/卸载停止；无活动任务不轮询。解析/账号/笔记命令完成精准invalidate，旧采样失败时保留并标示过期。

需要补齐的接口边界如下，最终名称可按仓库风格调整，职责与上限不可省略：

| 服务 | 规划方法/返回 | 用途 |
| --- | --- | --- |
| NoteService | 扩展ListNotes(ListInput) -> Page(items,total,facets,cursor) | 全库筛选和本地页码 |
| NoteService | ResolveSummaries(note_ids最多200) -> 有序summaries+missing_ids | 跨查询选中的当前快照重校验 |
| DownloadService | 扩展ListTasks/QueryHistory -> Page含total/facets/history_at_ms | 分组与时间口径，不改变旧请求缺省意义 |
| DownloadService | ApplyBatch(具名action枚举,task_ids最多200) -> 每项状态/错误 | 暂停/恢复/重试，部分失败可追溯 |
| WorkspaceService | Snapshot(day_start_ms,day_end_ms) -> 轻量Snapshot | 首页只读概览 |

ApplyBatch的幂等依据是每个目标状态与任务revision：重复Pause/Resume仅在已到目标状态时返回当前状态；Retry不能把已Running的任务再次入队。实现时明确batch request_id与请求指纹、有限期重复提交结果复用；不会把失败重试与新建任务混用。不要求把所有任务操作合成数据库原子事务，因为既有状态机包含worker取消和文件处理；返回逐项结果才是真实语义。

## 10. 设置页：对齐、清晰、可解释

### 10.1 卡片结构

```text
同排： [外观：三个主题预览选项 + 当前生效状态] [下载：目录 + 并发]
下一排： [缓存概览与容量，占整行]
下一排： [远端请求，占整行]
最后： [本地数据与版本，占整行]
有修改时： [未保存状态                         撤销 / 保存]
```

设置保留用户明确要求的卡片布局，都是同级卡片；缓存卡片内部用无框metric行、bar和列表，不再套小卡片。

外观/下载使用两列同等网格轨道与`align-items:stretch`；Card为flex column、body flex:1。桌面共同min-height约260px但不固定height；下载路径换行或校验增加高度时整排一起长。低于约980px可用Content宽度转单列，不要求两张相距很远的卡片强制等高。移除旧全局margin-top，通过grid gap控制间距。

外观三种选项仍为radio语义，可用简洁表面预览展示明/暗/跟随系统，尺寸一致；当前模式用图标+文字+选中标记，不仅依赖颜色。下面的“当前生效：浅色/深色”和跟随系统状态是真实状态，给卡片足够信息，不添加虚假的偏好开关填空。

下载目录使用可伸缩输入与图标文件夹选择；恢复默认是就近次要操作。并发InputNumber显示笔记单位，仍为1-32整数，错误消息在控件下方、不溢出Card。预览主题未保存时保存栏保留；刷新指标不会导致dirty或提交Form。

### 10.2 缓存概览的直观呈现

默认优先展示三个不同含义的数值：搜索页命中率、用户列表页命中率、前端本地切页总次数。数值旁给命中/读取分母、样本为0时“暂无读取”。不把会话存活校验计数与页面命中混成总命中率。

容量区使用五行（搜索会话/搜索页面/用户资料/用户列表会话/用户列表页面）：名称、`size / capacity`、水平占用条、命中率或详情入口。策略和TTL相同则只在卡片header显示一次；不同策略/TTL时逐行显示差异，不能硬编码永远FIFO30分钟。

占用率=`clamp(size/capacity,0,1)`；条形仅表达容量，不表示命中率。高占用是缓存正常行为，用中性/主色而不是默认红色告警。命中率也不设置未经证据验证的“低于80%异常”阈值。

默认展示“容量淘汰N次”“到期N次”“主动失效N次”具名计数，搜索与用户分别可查看，不再拼成`1 / 2 / 3`让人猜。

“详细统计”折叠区域保留逐缓存命中/未命中/原生淘汰与会话存活校验说明，供技术用户诊断；普通使用不需要展开两张宽表。指标全部有数值文本，bar不是唯一表达。

### 10.3 远端请求卡片

四行分别为搜索、用户资料、发布、收藏，固定网格列显示请求次数、失败次数、平均耗时；失败有次数与比例，0次显示“暂无请求”。平均耗时以已完成请求计算，ms/s统一格式；采样到只有在途请求时显示“等待完成”，不把0ms当成功响应。

当前users.RequestMetrics有completed，search.CacheMetrics尚未对外暴露完成数；该阶段为search增加remote_completed字段，平均耗时沿用后端，不从全部请求数反推。不要合并四类平均值，也不绘制没有历史采样数据的趋势图/P95。

采样时间和“启动后累计”放header次要行。手动刷新同时更新缓存与请求卡片，共享一个`['cache-observability']`Query，不能各卡片各请求一次。刷新失败保留旧数据且标示，首次失败显示局部重试。

前端切页统计保留搜索/发布/收藏细分；它与后端页命中分别显示。Tooltip解释口径只用于必要数据歧义，不用长教程占画面。

设置缓存入口继续兼容`/settings?section=cache`，可扩展`scope=search|users`定位相关行；定位在Shell滚动恢复之后执行。聚焦区域有可访问名称，采样不访问平台、不调用cache.Get，不改变命中数。此轮不新增清缓存/重置统计按钮，也不使TTL和容量变成未经设计的可编辑表单。

## 11. 共享实现边界与样式治理

| 目标组件/模块（新增为规划项） | 责任 |
| --- | --- |
| shell/TitleBar.tsx、route-metadata.ts、navigation-session.ts | 全宽窗口栏、标题/历史规则，不加载业务详情 |
| shared/navigation/user-space-target.ts、shared/components/AuthorLink.tsx | 统一作者链接和账号上下文 |
| shared/components/ContentToolbar.tsx | 可换行的紧凑操作带，不生成可见大标题 |
| app/welcome及workspace API | 首页概览，只读数据和快捷入口 |
| notes/library-state.ts | 有界ID选择、页码和视图恢复，最多200选中 |
| downloads/TaskRow.tsx、TaskToolbar.tsx | TaskList中行与筛选拆分，队列/历史共享行为但不同展示 |
| settings/cache-metrics.ts、CacheOverview.tsx、CacheRequests.tsx | 纯数据投影与同一Query下的可视化，不分别请求 |
| shared/styles/shell.css、library.css、task-workspace.css、settings.css、home.css | 各owner局部样式，少量共享token |

抽取针对真实重复，不一次建立通用仪表盘引擎。PageHeading保留给仍需要内容标题的局部页面/工具，不全局改成display:none。已有CSS逐文件核对引用后移动/删除，避免影响笔记详情Card或下载配置Card。

所有新增封闭状态使用具名Go int8枚举，时间毫秒，SQL集中，契约由Wails生成。无需改平台签名、媒体下载状态机、Cookie保护或已有FIFO策略；这些能力以回归守住。

## 12. 成功标准与开发边界

- 用户无需绕经详情页，任意有效作者位置一次点击进入用户空间；返回原过滤/页码/选择/滚动都在。
- 初始1280×720上，每个目标页首先看到可用输入/筛选与内容；没有重复页面大标题和指定无用按钮。
- 全宽TitleBar与侧栏收起状态互不影响，任何抽屉/预览/Modal不会遮挡原生窗口控制。
- 本地笔记搜索能找到第二页以外记录；总数/类型数是同一过滤定义，选择跨查询可可靠准备下载。
- 首页0值真实、点击口径正确；数据库/事件断连不显示假0，不误把文件数和快照数当笔记数。
- 设置外观与下载同排上下边界对齐；长路径/错误校验/深色模式不破坏等高；缓存先读到有效信息再看诊断。
- 性能无重复SDK事件订阅，无统计导致每字节数据库查询，无打开首页或设置自动执行平台请求。

主体实现和离线回归已交付，像素级视觉仍未验收。支持的明暗视口检查按合批方式进行，集中修复，最多一次确认复验；不无限循环打磨。此前禁止的Node后台服务启动方式继续禁止；当前明确留下人工原生视觉验收，不用jsdom层级测试冒充实际像素正确。
