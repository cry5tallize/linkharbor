# 抖音平台接入实施计划与进度

制定日期：2026-11-13。状态：**VERIFY，三个阶段的功能代码与离线闭环已完成，真实平台与原生桌面验收待完成**。

目标：基于现有 `internal/platform/douyin` SDK，让抖音作品进入 LinkHarbor 统一的账号、解析、笔记库、用户空间、搜索和下载流程。本文同时作为执行清单和验收台账；后续实施直接更新本文。

## 1. 范围与交付顺序

按三个可验收阶段推进：

| 阶段 | 交付结果 | 任务 | 实施 / 验收 |
| --- | --- | --- | --- |
| A：作品闭环 | 添加并校验抖音账号，解析长链/分享短链，查看视频、图文和实况素材候选，保存到库并下载，重启后可查看 | DY-00～DY-06 | 代码与离线闭环完成；原生与实网 VERIFY |
| B：作者闭环 | 打开用户主页、浏览发布作品、分页、选择作品解析下载，以及后台作者批量采集 | DY-07 | 发布列表与后台采集离线通过；实网 VERIFY |
| C：搜索与交付 | 抖音综合作品搜索、筛选、分页、选择解析下载；三平台回归与正式构建 | DY-08～DY-11 | 搜索代码及离线测试通过；真实分页标识与整体验收 VERIFY |

本轮计划覆盖上述三个阶段，不把阶段 A 完成等同于全部接入完成。以下能力另列后续范围：

- 用户收藏列表：当前 SDK 未封装对应接口，不提供一个实际返回发布作品的“收藏”入口。
- 用户搜索：SDK 已有 `SearchUser`，本轮先完成作品搜索；后续可加“搜索用户 → 用户空间”入口。
- 直播搜索、直播流下载、评论、点赞收藏写操作、自动登录、独立音乐下载与转码合成。
- 分享短链跳到用户主页的自动导航：首轮明确提示使用展开后的主页链接，不把主页当作品提交。

## 2. 已核对的代码事实

本节保留制定计划时的代码基线；已实施变更与实际证据见第 13 节。

| 范围 | 当前实现 | 接入要求 |
| --- | --- | --- |
| SDK 客户端 | `douyin.New(Config)`、`Close()`；默认 Chrome_154，自管 Cookie、webid、msToken | 新增独立抖音 Sessions，保留 SDK 签名、指纹和 Cookie 行为 |
| 账号 | `GetMyUID`、`GetMySecUID`、`GetUserInfo`；没有与快手完全一致的 WhoAmI | 组合账号校验，区分数字 uid 与 sec_uid |
| 作品 | `GetWorkInfo` / `GetWorkInfoRaw`，视频、图集与图集内实况视频有 typed 字段 | 适配为 `content.Note`，保留 Raw 与全部可用候选 |
| 链接 | `ParseAwemeID` 支持 `/video/`、`/note/`、`/slides/`、`modal_id`；`SecUserIDFromURL` 仅作简单字符串截取 | 应用侧先校验 URL 和路径；SDK 辅助函数不承担平台识别与完整输入校验 |
| 分享 | 当前 SDK 没有独立分享短链展开接口，默认 HTTP 客户端不跟随跳转 | 新增无 Cookie、有界的短链展开器 |
| 作者分页 | `GetUserWorks` 接收 `max_cursor`，请求 count 固定为 18；有全量累积便利函数 | 桌面调用单页接口，不用 `GetUserAllWorks` 把所有结果攒进内存 |
| 搜索 | `SearchGeneral` 使用 offset/count/search_id，返回 cursor/has_more；data 为混合卡片 | 扩展业务分页契约，提取作品卡，不能按有效作品条数计算下一 offset |
| 平台识别 | `site.Platform` 目前只有 XHS=1、Kuaishou=2；裸数字及 `MS4w…` 形状会落入快手 ID 判断 | 新增 Douyin=3；抖音首轮使用明确 URL，保留原有裸 ID 兼容 |
| 解析路由 | Router、Space 只分发小红书和快手 | 注册抖音作品、作者、用户空间与短链适配器 |
| 搜索路由 | Runtime 直接注入 XHS SearchFetcher；`SearchService.Prepare` 写死 `site.XHS` | 按账号平台分发，搜索会话保存平台，提交引用携带真实平台 |
| 下载与封面 | 下载器按 CDN 域名选择 Referer，未知域默认小红书；UA 固定 Chrome/152；封面下载另有 HTTP 客户端 | 增加抖音请求策略，检查下载、封面及预览的完整路径 |
| 存储身份 | migration 0011 只增加 platform 列，作品/作者主键仍为原始 ID | 不能因为新增平台而覆盖同 ID 的其他平台数据，见第 4 节 |

以上是本地源码事实，不代表抖音真实网络能力已验收。SDK README 中的真实请求记录不作为本应用接入成功的证据。

## 3. 接入结构与改动范围

```mermaid
flowchart TD
    UI[账号 / 解析 / 用户空间 / 搜索] --> Bridge[Wails Bridge]
    Bridge --> Modules[accounts / notes / parsing / userspace / search]
    Modules --> Ports[业务定义的接口]
    Ports --> Router[Router / Space / 新增搜索分发]
    Router --> Adapter[internal/adapters/douyin]
    Adapter --> SDK[internal/platform/douyin]
    Adapter --> Content[internal/content]
    Modules --> Storage[storage / 快照 / 历史]
    Content --> Plan[共享下载规划]
    Plan --> Media[mediahttp 流式下载]
```

新增 `internal/adapters/douyin/`，预计包含 `sessions.go`、`account_probe.go`、`input.go`、`expand.go`、`convert.go`、`note_fetcher.go`、`user_fetcher.go`、`space_fetcher.go`、`search_fetcher.go`、`errors.go` 及相应行为测试。文件按职责增设，不要求照搬其他平台的所有文件。

| 范围 | 主要改动位置 |
| --- | --- |
| 平台定义与识别 | `internal/modules/site/{platform,detect}.go`，`frontend/src/shared/lib/platform.ts` |
| 生命周期 | `internal/app/runtime.go`，账号 Probe 注册、凭据失效、启动失败清理与 Close |
| 分发 | `internal/adapters/router/{router,space}.go`；新增搜索分发，处理 SearchID/Fetch |
| 账号与解析 | accounts、notes、parsing 的现有接口、校验与平台分支；新增抖音适配器 |
| 用户空间 | `internal/modules/userspace`，`frontend/src/features/users`，TitleBar 用户入口 |
| 搜索 | `internal/modules/search`、`internal/content/listing.go`、`internal/bridge/search_service.go`、`frontend/src/features/search` |
| 资源请求 | `internal/adapters/mediahttp`、`internal/modules/covers`；需要时增加共享的媒体请求策略 |
| 库与 UI 契约 | shared contracts/labels、账号表单、解析输入检查、库平台筛选、作品/作者链接与空态 |
| 数据与测试 | `internal/storage` 及集中 SQL、`internal/testkit`、`cmd/desktopcheck`、生成的 Wails bindings |

业务模块继续依赖自身接口和 `content`，不直接 import SDK。SDK 不依赖 accounts、storage、Wails 或前端；保持现有依赖方向测试。不同平台保留各自的 Client 和关闭语义。

## 4. 输入、身份与持久化约定

### 4.1 平台与 URL

- 新增显式 `Douyin Platform = 3`，不重排现存值；同步 Valid、String、各类标签和生成绑定。
- 首轮支持 `https://www.douyin.com/video/<aweme_id>`、`/note/<aweme_id>`、`/slides/<aweme_id>`，以及合法页面上的 `modal_id`；作者入口支持 `/user/<sec_uid>`。
- 支持 `https://v.douyin.com/<code>/` 分享短链及包含它的分享文本。解析 URL 后核对协议、主机、路径、用户信息、ID 长度与字符，再调用 SDK；恶意相似域名不得通过子串判断。
- 抖音裸数字 ID 和裸 sec_uid 不自动抢占现有快手识别规则。首轮提示使用抖音链接；后续若增加裸 ID，须使用明确平台上下文，同时修改前后端校验。
- 用户 uid、sec_uid、作品 aweme_id 均作为字符串传递，避免 JavaScript 精度丢失。抖音 `UserRef.ID`、作品作者 `NoteUser.ID`、账号 `Identity.UserID` 统一使用 sec_uid；数字 uid 保留为内部元数据，不混用为用户主页 ID。
- 短链展开最多 5 次重定向、总时限 15 秒；不携带账号 Cookie，不使用 SDK 的带 Cookie RawGet。逐跳校验 HTTPS 和允许的平台域名，检查最终是作品还是主页；缺 Location、循环及未知目标返回可理解的失败。

### 4.2 跨平台同 ID 保护

现有 migration 0011 明确选择单列作品/作者主键。本轮默认保留其结构，增加**事务内的平台冲突检查**：相同原始 ID 若已属于其他平台，明确拒绝本次写入，并保持已有作品、作者、快照、封面、下载历史不变。不能用覆盖 platform 或吞掉冲突来“接入成功”。

DY-00 必须核对的不只是 upsert：按 ID 查缓存、返回旧快照、去重、重解析引用选择、作者关联、下载 claim 和封面复用，都要防止跨平台误命中；在产生可见副作用前返回冲突。混合平台批量输入若存在同 ID，不能先按 ID 合并再判断平台。

此方案的明确限制是不同平台同 ID 无法同时入库。若接入样本或产品要求必须支持共存，先把 DY-00 标记 BLOCKED，补充并实施平台复合身份迁移方案，再开放抖音写入。迁移需覆盖外键、唯一约束、引用、文件缓存、API 与路由，不临时给原始 ID 加前缀或改写既有任务计划。

新增枚举本身不要求数据库迁移：当前 platform 列没有限定为 1/2。本次追加 `0012_download_platform.sql`，根据不可变快照修正历史下载任务的平台，后续新任务从快照继承平台；已用重开数据库的迁移测试核对 plan_hash 不变。其他变更新增迁移时按最新编号追加，禁止修改旧迁移文件；使用隔离旧版本数据库验证。

## 5. 会话、账号和错误处理

- 抖音按账号 ID + CredentialVersion 创建独立客户端，复用现有 lease/retire 语义；更新 Cookie、禁用、删除时取消旧请求，最后一个 lease 释放后调用 SDK `Close()`。不在共享客户端中反复 SetCookies 切换多个账号。
- 账号校验先验证 Cookie 格式与必要会话字段，按 SDK 已有 Cookie 解析规则识别字段；缺 UIFID 等信息显示准确提示，不伪造登录成功。使用 `GetMyUID`、`GetMySecUID`、`GetUserInfo` 得到身份，检查空 ID、身份一致性与凭据版本。
- 只有明确登录失效证据才标 Expired；挑战/验证码标 Restricted，429 为限流，网络错误或身份接口结构变化为 Error。`GetMySecUID` 的 creator 失败可能由 HTML 兜底处理；最终失败不能直接推断 Cookie 已过期。
- 统一把 SDK `RiskError`、HTTP 状态、响应业务码、空/非 JSON、超时与取消映射到应用现有失败类型。业务码非零即使携带部分数据也要按语义处理，不能当正常空列表。
- 同一账号的适配器业务调用默认串行，最小间隔建议 1 秒；详情、列表、搜索、校验共用预算。说明这一预算不等于一个业务调用内部的所有 SDK HTTP 请求数量；msToken/webid 握手仍有超时和取消。
- 不对风控、登录失效、429 自动循环；网络/5xx 的有限重试只保留一个负责层，避免 SDK、适配器和任务执行器叠加重试。
- 接入前处理 SDK 当前 `io.ReadAll` 无响应上限、默认跳过证书校验这两个具体点：元数据响应建议上限 16 MiB，HTML 兜底同样有界，CDN 文件继续走流式下载；注入保留 Chrome_154 的正常证书校验客户端，或对 SDK 构造做最小修正。保留签名算法与请求参数。
- SDK 默认日志会记录请求路径和网络错误。接入时提供脱敏 Logger，禁止把 Cookie、签名 URL、RiskError.Body 或原始错误全文直接写入用户错误与日志；Raw 继续由现有快照机制控制。

## 6. 作品和媒体转换

作品详情使用 `GetWorkInfoRaw` 获取一次原始响应，再解析为 typed 数据并转换，避免为 Typed/Raw 重复请求。校验返回 aweme_id 与请求一致，检查业务码、可选指针和媒体可用性。

| 抖音字段 | 统一模型与规则 |
| --- | --- |
| aweme_id、aweme_type、desc | ID 保留原值；业务 Type 按真实媒体映射 video/normal，原始类型另存 Extra；没有独立标题时正文保留 desc，展示标题和文件名按既有长度规则派生 |
| author.sec_uid、nickname、avatar_* | NoteUser / UserProfile；缺 sec_uid 时不把数字 uid 填入，保留明确警告与原始元数据 |
| create_time | 先确认单位并检查溢出，秒转 UTC Unix 毫秒；未知修改时间留空 |
| statistics | 点赞、评论、收藏、分享等保留；区分缺失与实际 0，不能只在大于 0 时填值 |
| Video.PlayAddr、PlayAddrH264、PlayAddr265、BitRate、DownloadAddr | 转为独立视频候选；同一 rendition 的 URLList 首地址 + 备用地址；不同编码/码率/清晰度不丢失，DownloadAddr 标明来源，不宣称所有地址都无水印 |
| video.cover/origin_cover/dynamic_cover | 按封面类型保留，选可解码静态图用于本地 WebP；兼容当前封面服务从首个 Images 项选候选的行为，封面不混进正文图片下载序号 |
| images[].url_list、download_url_list | 保留逻辑图片顺序与各来源候选；区分 URL 备份与真正格式/清晰度变体，不能把备用 URL 伪装成多个图片 |
| images[].video、clip_type、live_photo_type | 实况动态视频挂在对应图片的 motion 候选，HasLivePhoto 来自实际可用素材；仅有标记无视频时警告，不伪造实况 |
| 音乐、标签、未知字段 | 标签按可识别字段转换，其他信息和未知原值留在 Extra/Raw；不扩大基础下载媒体类型 |

清晰度、codec、容器、时长、字节数按实际字段转换，不把 `gear_name` 等同于分辨率。默认候选顺序稳定；同一响应重复转换应得到相同候选 ID、计划与图片序号。图片排除、实况联动排除、全部/自定义候选继续复用共享下载规划。

没有可下载素材、仅直播/广告/不支持的作品形态返回明确失败或列表警告，不保存空壳成功记录。SDK Flex 类型可能抹平字段缺失与零值，必要时结合 Raw 判断；不只依靠 typed 零值推断字段存在。

## 7. 下载、封面与预览

- 正式媒体仍由 `mediahttp` 流式下载，复用备选 URL、落盘校验、原子替换、任务并发、历史去重与重启恢复。
- 为已确认的抖音 CDN 添加域名边界匹配和 `https://www.douyin.com/` Referer，至少核对 SDK 样本中的 douyinvod.com、douyinpic.com；重定向后也必须保留正确策略。不同平台混合队列不得互相借用 Referer。
- 抖音媒体 UA 与配置的 SDK Fingerprint 对齐，不继续套用固定 Chrome/152。优先通过可复用的媒体请求策略计算 Referer/UA，执行器只接收白名单请求信息，不持久化 Cookie 或任意 Header。
- 核对静态封面下载、解析详情图片/视频预览与下载后本地预览。浏览器直接请求不能自定义受保护 Header；若真实验证需要代理，增加仅允许已保存快照候选 ID 的有界媒体入口，支持必要的 Range/取消，不提供任意 URL 代理。
- 媒体不携带账号 Cookie。现有任务的持久计划与指纹保持兼容；若实际必须扩展请求元数据，先定义版本与旧计划读取规则，再实施。
- CDN 403/URL 过期给出重解析提示，不静默刷新并替换正在执行的持久计划；无可用封面时正常显示占位，不阻塞作品解析。

## 8. 用户空间与后台作者采集

抖音只开放 Posted，前后端都拒绝 Collected，不返回假的空收藏。用户空间和后台采集共用作品摘要转换，但沿用各自已有的生命周期和缓存机制。

`GetUserWorks` 的 `max_cursor` 原样保留为字符串；使用返回的 has_more 判终页，不因为请求 count=18、业务默认页大小不同或返回短页就提前终止。空终页合法；has_more=true 时游标缺失、不前进或循环必须报告，失败与取消不提交下一游标。

按 aweme_id 去重，在保持远端游标的前提下跳过无法转换条目并返回 warning；过滤完为空但游标前进仍可继续，不自动无限补满。保持现有页数、条数、响应体和缓存容量上限，采集范围过滤、暂停恢复、凭据版本隔离、页面离开不取消后台作业均不变。

## 9. 综合作品搜索

### 9.1 业务契约与平台分发

搜索平台来自账号，后端验证账号平台并写入会话；前端显式选择搜索平台，只列该平台且具备搜索能力的账号。首轮搜索支持 XHS 与 Douyin，不向用户展示不能搜索的 KS 账号。

`search.Page` 增加 Platform 供卡片、作者入口及选择恢复使用；`Resolve` 返回平台、账号、凭据版本与引用，Bridge 用该平台调用 `StartRefs`，移除写死 `site.XHS` 的逻辑。账号/平台/关键词/筛选变化清理不匹配选择和旧预览；迟到响应不能覆盖新搜索。

### 9.2 游标与 search_id

消费方的 `FetchOptions` 增加不透明 Cursor，`SearchNotesPage` 增加 NextCursor 与返回的 SearchID。会话保存平台、下一游标和搜索标识。前端继续使用页码浏览已缓存页，远端下一页必须按顺序沿返回游标获取；不能 `(page-1)*有效作品数` 计算 offset。

保留 XHS SearchID 的预生成行为；Douyin 首次请求使用空 SearchID，之后从 Raw 中经 fixture 确认的位置提取返回值。当前 `SearchGeneralResult` 未直接定义综合搜索 search_id，不能误用直播房间类型里的字段，也不能在 Adapter 全局 map 偷存状态。

实现说明：当前候选读取位置为顶层 `search_id` 和 `log_pb.impr_id`，已用合成 fixture 验证读取和传递，不代表已确认真实响应。DY-08 仍需确认真实返回位置与必需性。缺失策略已实现：若缺失导致无法继续，明确限制到已获取页并给出原因，不伪造 ID。混合卡片过滤后零作品但游标前进时保留真实 has_more；重复/无效游标不得无限翻页。搜索保持现有 TTL、容量、50 页/1000 条上限及凭据隔离。

### 9.3 筛选映射

| 应用筛选 | 抖音参数 | 行为 |
| --- | --- | --- |
| 综合 / 最多点赞 / 最新 | SortType=0 / 1 / 2 | 支持；最多评论、最多收藏对抖音隐藏并在后端拒绝 |
| 不限 / 一天 / 一周 / 半年 | PublishTime=0 / 1 / 7 / 180 | 转换参数，不直接传应用 0/1/2/3 |
| 不限 / 视频 / 图文 | ContentType=0 / 1 / 2 | 已核对应用 Kind=0/1/2，显式映射并断言请求 |
| 全部 / 已看 / 未看 / 关注 | SearchRange=0 / 1 / 2 / 3 | 逐项映射并验证 SDK 请求 |

只提取可解析的作品卡，跳过用户、联想、音乐和直播卡；保留必要 warning 与过滤计数。搜索摘要不是完整快照，选择后仍进入后台详情解析，再创建下载任务。FilterDuration 首轮不新增 UI。

## 10. 可勾选实施清单

状态：`TODO` 未开始；`DOING` 实施中；`VERIFY` 代码完成待验收；`DONE` 验收完成；`BLOCKED` 有明确阻塞。只有一个任务所有子项及其验收完成，才能将任务标为 DONE。

**实施进度：8 / 12 个任务 DONE，4 个 VERIFY。** VERIFY 项已有代码，保留未完成的真实响应或原生验收子项。 首个可交付闭环为 DY-00～DY-06。下列任务、进度表和记录同步更新；完成后填写提交与验证证据。

### DY-00 输入与数据身份基线

- [x] 固定 URL 支持矩阵、裸 ID 歧义处理、uid/sec_uid 约定和三平台同 ID 场景。
- [x] 排查按 ID 的缓存、库、作者、批量去重、重解析和下载入口，实施事务内冲突保护及读取保护。
- [x] 加入跨平台相同作品/作者 ID 的用例：失败明确、旧数据与历史不变；记录是否需转复合身份迁移。

验收：平台冲突不能返回其他平台快照，也不能覆盖记录。依赖：无。

### DY-01 平台定义与纯输入解析

- [x] 新增 Douyin=3、平台有效性与平台专属 ID 校验、规范作品/作者 URL 生成。
- [x] 实现抖音长链/主页解析、分享文本提取，前后端平台识别结果一致。
- [x] 覆盖 modal_id、尾斜线、query/fragment、伪造主机、错误路径及数字 ID 兼容。

验收：无网络识别正确，不将抖音链接当快手，不改变现有裸快手 ID 归属。依赖：DY-00。

### DY-02 Sessions、账号校验与 SDK 请求约束

- [x] 新增租借会话、账号 Probe、错误映射与脱敏日志，完成 Cookie 格式及身份解析。
- [x] 补齐限速、超时取消、响应上限、证书校验，保留签名及 Chrome_154。
- [x] Runtime 注册 Probe、会话失效与关闭；覆盖初始化失败清理和并发凭据更换。

验收：旧凭据结果不写回，新旧账号不串会话，退出释放客户端；Expired/Restricted/网络错误区分正确。依赖：DY-01。

### DY-03 作品详情与媒体转换

- [x] 接通 Raw 详情与 NoteFetcher，一次请求获得 Raw/Typed，核对响应 ID/状态。
- [x] 实现视频、图文、实况、封面、作者、时间、统计和全部媒体候选映射。
- [x] 增加缺字段、零值、多备份、多码率、无媒体、未知类型及候选稳定性 fixture 测试。

验收：生成共享规划可消费的完整快照；Raw 可按设置保存，媒体顺序稳定、无伪造字段。依赖：DY-02。

### DY-04 分享短链与解析路由

- [x] 实现独立无 Cookie 短链展开器，逐跳校验、循环检测、超时和取消。
- [x] Router 接通 Resolve、ExpandURL、FetchNote，注册后台单条/批量作品流程。
- [x] 覆盖分享文本、短链转视频/图文、跳主页、失效链接、跨域目标和混合平台批量输入。

验收：长链和作品短链进入同一抖音后台流程，错误可定位到输入；已有暂停/恢复和账号按源选择有效。依赖：DY-01、DY-03。

### DY-05 下载、封面与预览适配

- [x] 增加抖音 Referer/UA 请求策略，覆盖重定向、备选地址与混合平台队列。
- [x] 对齐视频封面缓存、图文/实况预览和本地预览；真实验证需要时实现受限媒体入口。
- [x] 用本地 CDN fixture 验证 Header、403、过期 URL、HTML 冒充媒体、取消及失败保留原文件。

验收：视频、图集和实况分别可按默认/自定义配置下载，历史与重启恢复可用，旧任务仍可读取。依赖：DY-03。

### DY-06 账号、解析与库的桌面入口

- [x] 账号选择器、Cookie 提示、平台标签、输入占位与解析检查支持抖音。
- [x] 作品/作者链接、库平台筛选、详情和候选选择使用实际平台，不残留二平台分支假设。
- [ ] 重新生成 Wails bindings，完成“保存账号 → 解析 → 入库 → 预览 → 下载 → 历史”离线集成与桌面验收。

验收：阶段 A 可实际操作；遇到缺账号、失效 Cookie 和无媒体有可恢复提示。依赖：DY-04、DY-05。

### DY-07 用户空间与后台作者批量解析

- [x] 实现 Profile、Posted 单页、后台 FetchUser/FetchUserPage，并接入 Router/Space。
- [x] 更新 `site.AuthorRef`、用户空间前后端校验、TitleBar 入口和作者跳转；拒绝抖音 Collected。
- [x] 覆盖 0/短/多页、count=18、重复作品、空有效页、游标异常、凭据更换、缓存回看及采集暂停恢复。

验收：浏览主页发布作品并选择下载；作者批量任务离开页面、重启后仍按现有机制恢复。依赖：DY-06。

### DY-08 搜索分页与平台契约改造

- [x] 消费方增加不透明 Cursor、NextCursor/返回 SearchID，会话存真实平台与远端分页状态。
- [ ] 实现按账号平台的搜索分发，保留 XHS 预生成 SearchID；准备搜索样本确认抖音返回 search_id。
- [x] 修改 Resolve 与 Search Bridge，去掉 `StartRefs(site.XHS, ...)`，同步 DTO 和绑定。
- [x] 用两平台假的 Fetcher 覆盖缓存、顺序分页、失败重试不前进、平台切换及凭据版本隔离。

验收：业务模块不依赖 SDK，XHS 搜索请求兼容，抖音分页状态不藏进适配器全局缓存。依赖：DY-02、DY-03、DY-06；可与 DY-07 独立推进。

### DY-09 抖音搜索适配器

- [ ] 接入 SearchGeneral，提取作品卡、摘要、引用、真实 cursor/has_more 和经验证的 search_id。
- [x] 实现排序/时间/类型/范围映射，后端拒绝不支持的筛选，不静默降级。
- [x] 覆盖混合卡片、过滤后空页、重复 ID、游标循环、缺 search_id、业务错误和选择范围校验。

验收：选择的抖音搜索结果作为抖音作业解析；不会调用 XHS 详情接口或复用其他账号结果。依赖：DY-08。

### DY-10 搜索 UI 与跨页面恢复

- [x] 增加搜索平台与对应账号选择，只暴露支持能力的筛选，切平台重置不兼容项。
- [x] 搜索卡、作者主页、详情解析、下载提交及恢复状态携带实际平台。
- [x] 覆盖 XHS/Douyin 切换、迟到响应、缓存翻页、选中项提交、离页返回与错误重试。

验收：搜索 → 选择 → 后台解析 → 下载闭环与现有体验一致，KS 无误导搜索入口。依赖：DY-09。

### DY-11 回归、真实样本与交付

- [x] 完成第 11 节自动验证矩阵，记录命令、结果和已知基线差异。
- [ ] 使用用户自行配置的账号完成真实视频、图文、实况、作者分页和综合搜索验收，记录脱敏结果。
- [ ] 完成 Windows 正式构建、原生窗口操作与重启检查，更新 README、文档索引和总台账，登记最终提交/产物。

验收：阶段 A/B/C 均通过；未验证项保留 VERIFY，不以 SDK 自测或离线 fixture 代替真实桌面验收。依赖：DY-07、DY-10。

## 11. 验证矩阵与执行命令

| 层次 | 必验行为 | 证据 |
| --- | --- | --- |
| 输入 | 长短链、分享文本、主页、modal_id、恶意相似域、裸 ID 不误分类 | 前后端表驱动输入用例 |
| 会话 | 创建/复用/撤销、旧版本晚到、账号隔离、关闭、限速取消 | 假账号源 + 注入 HTTP 客户端 |
| 错误 | HTTP 200 风控、登录失效、429、5xx、空/非 JSON、业务码非零、超大响应 | SDK/适配器离线 HTTP fixture |
| 转换 | 视频多档、图文多图、部分实况、缺失/零值、封面、未知类型、秒到毫秒、ID 字符串 | Raw fixture → 规范快照 → 候选/计划断言 |
| 数据 | 同 ID 跨平台读写拒绝、库筛选、作者关联、旧快照/历史、重解析引用 | 临时 SQLite + 真实 Repository；需要时旧库升级测试 |
| 媒体 | Header、重定向、备用地址、403、内容校验、封面失败降级、实况排除 | 本地媒体服务器 + 文件/历史检查 |
| 作者 | 空终页、短页继续、循环游标、count 与实际数量不同、批量恢复 | 两种消费者的分页与恢复测试 |
| 搜索 | XHS 回归、抖音游标、search_id、混合卡片过滤、筛选映射、真实平台提交 | 请求参数断言 + 业务/Bridge 集成测试 |
| UI | 平台账号匹配、标签链接、选择不串、迟到响应隔离、禁用收藏与不支持排序 | 相关 Vitest 行为测试 + 原生人工验收 |

离线测试不读取真实 Cookie，不调用抖音。真实平台验收在功能完成后单独执行，账号通过应用配置；不把 Cookie、带签名 URL 或原始个人信息写进测试和实施记录。

按任务先跑相关包与相关前端测试；公共契约整合后执行一次完整验证：

```powershell
# 仓库根目录
go test ./...
go vet ./...
wails3 generate bindings -clean=true -ts -i

# frontend 目录；生成绑定后再检查前端
pnpm check
pnpm exec vitest run --maxWorkers=1 --testTimeout=15000
pnpm build
```

本轮接入需要新增 desktopcheck 抖音 fixture，验证作品/作者收集、三类媒体下载与持久历史。最终 Windows 构建沿用仓库现有构建流程，产物为 `bin/linkharbor.exe`。

此前下载页自动化有已记录的失败/波动，用户已人工验证并明确暂不处理。本计划不把修复该历史问题纳入抖音功能任务；实施时仍检查新改动相关回归，出现新增问题要处理，不能把全部失败一概归为旧基线。

## 12. 进度总表

| 任务 | 状态 | 完成日期 | 提交 / 验证证据 / 阻塞原因 |
| --- | --- | --- | --- |
| DY-00 输入与数据身份基线| DONE | 2026-11-13 | 事务冲突、跨平台缓存与同批次同 ID 拒绝；原数据不变；无复合身份迁移 |
| DY-01 平台定义与纯输入解析| DONE | 2026-11-13 | Go 输入表驱动 + 前端抖音输入/导航测试；数字裸 ID 保持快手 |
| DY-02 Sessions、账号与请求约束| DONE | 2026-11-13 | 会话退役、凭据版本、账号 uid/sec_uid、HTTP 错误、证书与 16 MiB 上限测试通过 |
| DY-03 作品详情与媒体转换| DONE | 2026-11-13 | 三类合成响应经真实 SDK 请求/转换；备选地址、零值/缺失、候选稳定性与异常媒体测试 |
| DY-04 分享短链与解析路由| DONE | 2026-11-13 | 无 Cookie 短链重定向与循环/越域/主页拒绝测试；后台批量 CLI 3 完成/0 失败 |
| DY-05 下载、封面与预览| DONE | 2026-11-13 | 默认/全部媒体离线下载均 3 任务成功，Header 重定向测试及持久历史通过；真实 CDN 待总验收 |
| DY-06 账号、解析与库入口| VERIFY | — | 账号/解析/库 UI、生成绑定与正式构建完成；原生账号操作和实网媒体预览未验 |
| DY-07 用户空间与作者采集| DONE | 2026-11-13 | 真实 parsing + 合成抖音样本：两页发现去重为 3 条，3 完成/0 失败；实网另列 DY-11 |
| DY-08 搜索分页与平台契约| VERIFY | — | 平台/游标契约、Resolve/Bridge、XHS 兼容及失败不推进测试通过；真实 search_id 返回位置未确认 |
| DY-09 抖音搜索适配器| VERIFY | — | 作品卡过滤、参数映射与分页保护已实现；仅验证合成顶层 search_id / log_pb.impr_id，实网待验 |
| DY-10 搜索 UI 与恢复| DONE | 2026-11-13 | 搜索平台/账号匹配、受支持排序、作者导航、缓存恢复实现；搜索页 15 项针对性测试通过 |
| DY-11 回归与交付| VERIFY | — | Go 全量 test/vet、前端 check/build、离线 CLI 与 Windows 正式构建通过；前端全量 147/148 通过，1 项既有下载视图超时；真实平台/原生待验 |

更新方式：开始一项改 DOING；代码完成但缺真实平台或原生验证时改 VERIFY；验收完成才勾选全部子项并改 DONE。阻塞记录具体条件、影响阶段和恢复动作。范围或方案有变化先更新对应章节，不仅在日志里补一句。

## 13. 实施记录

| 日期 | 任务 | 变更 / 结论 | 验证 / 产物 |
| --- | --- | --- | --- |
| 2026-11-13 | 规划 | 完成本地 SDK、Router、账号、搜索、媒体及存储盘点；确定三个交付阶段和 12 项任务 | 仅文档，功能进度 0/12；未运行真实平台请求 |
| 2026-11-13 | DY-00～DY-05 | 增加 Douyin=3、URL/短链、独立 Sessions/Probe、Raw 作品转换、图文备用 URL、Header 策略与凭据退役。禁止跨平台同 ID 覆盖与混合批次误合并；SDK 开启证书校验并限制响应 | 相关 Go 测试通过；CLI 默认/全部候选均 3 任务成功；迁移 0012 修复任务平台且保留 plan_hash |
| 2026-11-13 | DY-06～DY-10 | 账号/库/用户空间/作者入口接入抖音；后台作者单页分页；搜索平台分发、游标、search_id、真实平台提交与筛选映射；重新生成绑定 | 作者与作品批量各 3 完成/0 失败，重启历史 3 条；搜索页针对性 15 项、前期五文件 41 项通过；真实搜索标识仍 VERIFY |
| 2026-11-13 | DY-11 | 完成功能代码与离线验证；输出 Windows 正式程序，未读取真实账号 Cookie 或运行在线测试 | Go 全量 test/vet、前端 check/build 已通过；产物 bin/linkharbor.exe；前端全量 31 文件、148 项中 147 通过，1 项下载视图切换 10 秒超时（既有基线）；抖音相关测试通过 |

后续每个交付单元追加一行，记录实际完成范围、验证结果、未完成项和对应提交。Raw 字段位置、CDN 域名或权限行为经真实样本确认后，将结论回填设计章节。


### 本次验证明细

- `go test ./...`、`go vet ./...` 通过；后续补充的跨平台批次冲突、下载平台迁移和账号 Raw 响应检查均运行相关包测试通过。
- 重新生成 Wails bindings，`pnpm check` 与生产构建通过。前端完整报告为 31 文件、148 项，147 通过、1 失败；失败是 `TaskList.test.tsx` 的 `switches List and Grid without refetching or losing selection, and remembers the view`，显式 10000ms 超时，属于已记录的旧用例。依用户指示未扩展修复该问题。
- 搜索页单独运行 15 项通过，含抖音平台恢复及账号匹配；此前平台/输入/搜索/用户空间五文件 41 项通过。新增抖音 Go 测试覆盖真实 SDK 请求参数、账号 sec_uid、会话退役、分页、媒体备份、空响应/状态/超大响应、证书和短链约束。
- CLI 抖音作者收集、批量作品各 3 完成/0 失败；默认与全部候选各 3 个下载任务均成功，重开应用数据后 3 条历史 platform=3、失败文件为 0。视频样本仅为文件链路测试数据。
- `0012_download_platform.sql` 的旧任务回填通过重开数据库测试；原 plan_hash 保持不变。跨平台同 ID 明确拒绝，不宣称能够同时入库。
- Windows 正式产物：`bin/linkharbor.exe`。未启动真实账号会话或执行线上平台请求；账号校验、真实 CDN/预览、搜索返回字段与原生窗口操作仍待实测。

### 下一步验收入口

1. 新版账号管理添加抖音账号并校验，检查昵称/头像以及 Cookie 更新后的状态。
2. 分别输入视频长链、图文链接和分享短链，核对全部候选及预览；选择实况素材下载，检查磁盘结果与重启历史。
3. 打开抖音作者主页翻至少两页，从作者卡/下载任务返回同一作者；抖音不显示收藏。
4. 选择抖音综合搜索，验证类型/时间/排序及第二页；如果提示缺少搜索标识，保留该限制并通过去敏响应确认字段位置，不猜测或伪造。
5. 将验收结果回填 DY-06/08/09/11 的未勾选项与三阶段状态，确认后才改为 DONE。

## 14. 源码与既有约束索引

- [抖音 SDK 说明](../internal/platform/douyin/README.md)、[用户/作品 API](../internal/platform/douyin/api_user.go)、[搜索 API](../internal/platform/douyin/api_search.go)、[账号 API](../internal/platform/douyin/api_me.go)、[类型定义](../internal/platform/douyin/types.go)、[客户端](../internal/platform/douyin/client.go)。
- [平台定义](../internal/modules/site/platform.go)、[平台识别](../internal/modules/site/detect.go)、[Router](../internal/adapters/router/router.go)、[Space](../internal/adapters/router/space.go)、[Runtime](../internal/app/runtime.go)。
- [搜索模型](../internal/modules/search/model.go)、[搜索服务](../internal/modules/search/service.go)、[搜索 Bridge](../internal/bridge/search_service.go)、[共享摘要模型](../internal/content/listing.go)。
- [媒体执行器](../internal/adapters/mediahttp/executor.go)、[封面服务](../internal/modules/covers/service.go)、[现有多平台迁移](../internal/storage/sql/migrations/0011_platforms.sql)、[依赖方向检查](../internal/architecture/dependencies_test.go)。
- [账号与解析](03-accounts-and-parsing.md)、[下载系统](04-download-system.md)、[生命周期](05-contracts-and-lifecycle.md)、[总台账](07-roadmap-and-progress.md)、[用户空间](12-user-space-and-cache-settings.md)。
