# LinkHarbor 同风格架构图生成记录

使用内置 `image_gen` 工具，`transparent_background: false`，最终原图保存为 [architecture.png](architecture.png)，并嵌入 [README 架构概览](../../../README.md#架构概览)。

## 参考图与内容依据

- 参考图：[workspace-ui.png](workspace-ui.png)，仅参考蓝绿流动光带、玻璃卡片、瓷白背景、柔和光影与错落媒体卡片，不复制工作空间界面或统计数据。
- 工具参数：`referenced_image_paths: ["E:/code/xhs-desktop/docs/assets/readme/workspace-ui.png"]`。
- 这是一张系统架构示意图，非应用截图；箭头表示主要运行时调用与数据流，不表示 Go 包导入方向。
- 桌面服务和资源装配：`internal/app/run.go`、`internal/app/runtime.go`。
- 业务及平台分发：`internal/modules`、`internal/adapters/router`。
- 各平台独立适配与 SDK：`internal/adapters/{xhs,ks,douyin}`、`internal/platform/{xhs,ks,douyin}`。
- 统一模型、持久化和流式下载：`internal/content`、`internal/storage`、`internal/adapters/mediahttp`。
- 小红书与抖音接入桌面搜索，快手无关键词搜索；本地文件包括媒体和封面缓存。
- 提示词中的画幅为目标，以工具实际输出为准。生成结果作为原图保存，不后期编辑；代码路径与实现边界以源码和 README 文字为准。

## 完整提示词

```text
Use case: infographic-diagram. Asset type: a polished architecture illustration embedded in the LinkHarbor GitHub README. Generate ONE new finished raster image, wide landscape 16:10, requested 2560x1600, extremely sharp readable Chinese typography. Reference image 1 is STYLE ONLY: match its luminous porcelain-white background, cobalt-blue and sea-glass mint translucent flowing ribbons, sunlit frosted glass, fine periwinkle borders, soft realistic shadows, small warm apricot accents, delightful flowing spatial rhythm. Do NOT copy its dashboard content or window chrome. This new image is a SYSTEM ARCHITECTURE DIAGRAM, not an app screenshot. Preserve a large calm central diagram area; ribbons curve only through outer margins and NEVER cover labels or connectors. No cartoon mascots, no confetti, no neon, no laptop. Three tiny tilted nature thumbnail cards (flowers, coastal town, mountain tent) may sit outside diagram margins to echo reference and symbolize sources, but must be subordinate.
Header: exact brand "LinkHarbor" in elegant cobalt italic like reference, title "系统架构", subtitle "三平台独立接入，内容与下载统一管理". Footer exact "架构示意 · 基于当前源码". No "实际截图" footer; this is a diagram.
Create a carefully designed hierarchical architecture infographic with elegant rounded glass cards, small clear line icons, generous whitespace between connectors. Chinese node titles large and dark, code paths smaller but legible. No extraneous English marketing copy. Use arrowheads that clearly distinguish data flow from decorative ribbons. This represents logical runtime interactions, not a Go import dependency graph.
UPPER TWO FULL-WIDTH LAYERS:
Layer 1 a slim wide card "桌面界面" with subtitle "React · TypeScript · Ant Design", small service tags "解析" "搜索" "用户空间" "笔记库" "下载工作台". Small path "frontend".
Layer 2 a slimmer wide bridge card "Wails 3 服务桥接" with path "internal/bridge", small caption "服务调用 · 状态与进度事件". One double-headed blue connector between layer 1 and 2.
Layer 3 wide Go core card "Go 应用业务" with path "internal/modules", two compact rows of feature names "账号 · 解析 · 搜索 · 用户空间 · 笔记库" and "下载调度 · 封面 · 设置 · 概览 · 监控". Above or on corner a small side note "internal/app：统一装配与生命周期". Single blue downward connector Bridge → business.
LOWER AREA: THREE CLEAR VERTICAL LANES, left 42% width, middle 26%, right 28%, linked from business:
LEFT lane titled "平台接入", one card "平台路由" path "adapters/router", small text "按来源分发作品、作者、搜索"; arrow from business to router. Under router THREE SMALL SIDE-BY-SIDE colored platform cards with exact labels:
coral "小红书", code "xhs", caption "笔记 · 作者 · 搜索";
amber "快手", code "ks", caption "视频 / 图集 · 作者";
cyan "抖音", code "douyin", caption "作品 / 实况 · 作者 · 搜索".
Under these three cards a legible shared caption "各自的 adapters → platform SDK" and "独立签名 · Cookie 会话 · API 传输". Router branches clearly to each of three platforms, then all point down to a single thin card "平台 API" caption "小红书 / 快手 / 抖音". Do not imply Kuaishou supports keyword search or LivePhoto.
MIDDLE lane titled "统一模型与存储": top card "统一内容模型", path "internal/content", caption "作品 · 作者 · 媒体候选 · 访问引用". Dashed connector from business to content card, and a short dashed side connector from platform adapter area to content card; legend says "虚线：使用统一模型". Below it separate violet-tinted database card with small cylinder icon "SQLite 本地存储", path "internal/storage", caption "账号 · 设置 · 笔记快照" / "任务 · 下载历史". A SEPARATE SOLID LINE from business routes down along this lane's right edge to the database, labelled "读写记录"; content card must NOT be shown as a service calling the DB.
RIGHT lane titled "媒体下载与归档": top card "流式下载执行器", path "adapters/mediahttp", caption "下载计划 · 备用地址 · 文件校验". Arrow from business to this card labelled "下载计划". Beneath it two smaller vertically arranged cards "媒体 CDN" with cloud icon and "本地文件" with folder icon and caption "图片 · 视频 · 实况配对素材" / "封面缓存". Executor arrow to CDN labelled "请求媒体"; a separate executor arrow routes around CDN to local-files card labelled "流式落盘". Do NOT show CDN itself writing files. A subtle separate business-to-files connector labelled "封面缓存" is optional ONLY if perfectly clean and not crossing other labels.
All containers and arrows carefully aligned to a consistent grid, fine blue/teal connector strokes with visible arrowheads, explicit lane boundaries, 10% exterior breathing room. The diagram should feel like a beautiful detailed engineering product illustration in the SAME visual family as the reference, not a generic plain flowchart. No new capabilities, publishing, chat, livestream, external cloud database or login automation. No actual account or token data. Keep every architecture label faithful and Chinese text exact.
```
