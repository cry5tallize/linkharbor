# LinkHarbor 三平台 README 配图

更新日期：2026-11-13。使用内置 `image_gen`（imagegen）生成四张界面 PNG 和一张架构 PNG，`transparent_background: false`。最终原图复制到本目录，README 直接使用仓库内的相对路径。

**当前版本**：依据风格反馈，四张图已重新生成，采用更轻盈的蓝绿配色、流动光带和错落媒体卡片；首图补齐实时下载、七日完成结果、笔记构成、封面缓存与当前任务。当前完整提示词见[第二轮生成记录](imagegen-prompts-v2.md)，下方保留首轮提示词作为修订记录。

另新增同风格的[系统架构图](architecture.png)，以当前工作空间图作风格参考，替换 README 中的 Mermaid 展示。架构内容依据源码；参考图角色、完整提示词与调用参数见[架构图生成记录](imagegen-architecture-prompt.md)。

## 这次更新

所有新图统一使用 **LinkHarbor** 品牌，展示小红书、快手、抖音共用的本地内容工作流。原快手解析展示位替换为抖音解析；工作空间、笔记库与深色下载页一并重新生成。

四张界面配图是依据源码制作的**界面示意图**，不是实际截图或逐像素复刻；控件位置、图标、文案和图表可能与运行界面不同，以应用为准。账号、作品、链接占位符、日期、进度和速度均为合成示例，不代表真实用户或性能测量。每张界面图底部标注「界面示意 · 示例数据 · 非实际截图」。架构图单独标注「架构示意 · 基于当前源码」。

抖音功能代码及离线闭环已完成，实网与原生桌面验收仍待完成，见[接入台账](../../16-douyin-integration-plan.md)。配图不作为功能验收证据。

## 最终资产

| 文件 | 内容 |
| --- | --- |
| [workspace-ui.png](workspace-ui.png) | LinkHarbor 三平台工作空间：指标、实时下载、七日结果、笔记构成、封面缓存与当前任务 |
| [douyin-parse-ui.png](douyin-parse-ui.png) | 抖音作品解析：链接 / 分享文本、抖音账号、视频 / 图文 / 实况素材及选择下载 |
| [library-ui.png](library-ui.png) | 三平台笔记库：来源标签、本地搜索、媒体类型、卡片选择与批量下载 |
| [downloads-ui.png](downloads-ui.png) | 深色下载工作台：任务列表、进度、暂停恢复、重试及下载指标 |
| [architecture.png](architecture.png) | 同风格系统架构：桌面、Wails、Go 业务、三平台 SDK、统一模型、SQLite 与媒体下载 |

原 `kuaishou-parse-ui.png` 是旧版历史资产，README 已停止引用。

## 源码依据与边界

以下路径相对于仓库根目录：

- 品牌、导航和窗口：`frontend/src/app/shell/Sidebar.tsx`、`TitleBar.tsx`。
- 工作空间与图表：`frontend/src/app/welcome/route.tsx`、`WorkspaceCharts.tsx`。
- 解析输入与账号筛选：`frontend/src/features/parsing/InputComposer.tsx`、`input.ts`。
- 平台账号与 Cookie：`frontend/src/features/accounts/route.tsx`、`internal/adapters/douyin/account_probe.go`。
- 抖音作品与媒体适配：`internal/adapters/douyin/note_fetcher.go`、`convert.go`、`expand.go`。
- 作者空间与综合作品搜索：`internal/adapters/douyin/space_fetcher.go`、`search_fetcher.go`、`internal/adapters/router`。
- 笔记库与来源标记：`frontend/src/features/notes/library-route.tsx`。
- 下载任务及指标：`frontend/src/features/downloads`。
- 明暗主题：`frontend/src/app/theme/ThemeProvider.tsx`、`frontend/src/shared/styles`。

三平台支持范围不同：快手桌面端不提供关键词搜索、收藏列表或 LivePhoto；抖音桌面端接入综合作品搜索与发布列表，没有用户搜索、收藏或直播入口。实况仅保存接口实际返回的静态图与动态素材，不自动合成 Apple LivePhoto，不承诺所有视频地址无水印。

## 生成方式与完整提示词

以下为首轮生成记录；当前资产对应[第二轮完整提示词](imagegen-prompts-v2.md#完整提示词)。两轮均对四张图分别调用内置工具，不使用 CLI/API 回退。全部从文字描述重新生成；未传入旧图或实际截图，未修改应用图标。提示词中的尺寸为构图目标，实际尺寸由工具输出决定。图中的小型链接符号也是示意，不替换应用现有图标。

### 1. workspace-ui.png

```text
Use case: ui-mockup. Create a polished source-informed README desktop product visualization for LinkHarbor. Wide landscape 16:10, high resolution 2048x1280. This is a UI illustration with fictional data, not a real screenshot. One large front-facing Windows desktop window occupies 85% of image; elegant subtle pale blue exterior, soft shadow, crisp readable Chinese, restrained flowing blue light only outside window. App has full-width 48px native titlebar with navigation and Windows window controls (no macOS dots). Below titlebar 220px left sidebar with small abstract blue link icon, exact brand "LinkHarbor", subtitle "笔记工作空间". Navigation exact order: "工作空间", "解析笔记", "搜索笔记", "用户空间", "笔记库", divider, "下载任务", "本地空间"; bottom "账号管理", "设置", "v0.1.0". Light theme canvas #F6F7FB, white panels, fine #E7EAF1 borders, blue #4F6BFF primary, text #242B3D, secondary #6C7485, Microsoft YaHei typography, compact 8px rounded controls. Supported platforms are 小红书, 快手, 抖音. Source labels use restrained coral, amber and cyan respectively. No old names XHS-Go or XHS Desktop. No fabricated publishing, AI writing, chat, auto login, livestream recording, scheduled downloads, or speed limiting features. Kuaishou has no keyword search, favorites or LivePhoto. All images, accounts and values fictional. Avoid real tokens or cookies. Put exact readable footer OUTSIDE window "界面示意 · 示例数据 · 非实际截图". No other exterior marketing copy except requested heading. App should look like a working dense desktop tool, not a marketing infographic. Exterior heading "LinkHarbor", subheading "小红书 · 快手 · 抖音，一个本地工作空间". Sidebar selected 工作空间. Main header 工作空间 with shortcuts "解析笔记", "搜索笔记", "打开用户空间". Four KPI cards "本地笔记" 128, "下载中" 2, "需处理下载" 1, "今日完成" 18. Below three balanced charts: thin blue download speed line "下载速度" with 2.4 MB/s, "近七日完成" blue and teal daily bars, "笔记构成" donut labelled 图片 58 视频 62 实况 8. Below two panels: "最近笔记" three compact photo thumbnail rows with source tags 小红书 快手 抖音, titles 窗边的一束花, 小镇的一天, 山野露营日记; "最近任务" with 下载中 / 已完成 status and blue thin progress bars. Realistic nature thumbnails. Refined functional hierarchy.
```

### 2. douyin-parse-ui.png

```text
Use case: ui-mockup. Create a polished source-informed README desktop product visualization for LinkHarbor. Wide landscape 16:10, high resolution 2048x1280. This is a UI illustration with fictional data, not a real screenshot. One large front-facing Windows desktop window occupies 85% of image; elegant subtle pale blue exterior, soft shadow, crisp readable Chinese, restrained flowing blue light only outside window. App has full-width 48px native titlebar with navigation and Windows window controls (no macOS dots). Below titlebar 220px left sidebar with small abstract blue link icon, exact brand "LinkHarbor", subtitle "笔记工作空间". Navigation exact order: "工作空间", "解析笔记", "搜索笔记", "用户空间", "笔记库", divider, "下载任务", "本地空间"; bottom "账号管理", "设置", "v0.1.0". Light theme canvas #F6F7FB, white panels, fine #E7EAF1 borders, blue #4F6BFF primary, text #242B3D, secondary #6C7485, Microsoft YaHei typography, compact 8px rounded controls. Supported platforms are 小红书, 快手, 抖音. Source labels use restrained coral, amber and cyan respectively. No old names XHS-Go or XHS Desktop. No fabricated publishing, AI writing, chat, auto login, livestream recording, scheduled downloads, or speed limiting features. Kuaishou has no keyword search, favorites or LivePhoto. All images, accounts and values fictional. Avoid real tokens or cookies. Put exact readable footer OUTSIDE window "界面示意 · 示例数据 · 非实际截图". No other exterior marketing copy except requested heading. App should look like a working dense desktop tool, not a marketing infographic. Exterior heading "抖音作品，接入统一解析与下载". Sidebar selected 解析笔记. Main content two vertical columns: narrow left input panel around 36% and wide right results. Left heading "解析笔记", account selector labeled "解析账号" value "抖音 · 示例账号"; large multiline box containing harmless placeholder "https://www.douyin.com/video/<作品ID>" and "https://v.douyin.com/<分享码>/", helper "支持作品链接、分享短链与分享文本". Buttons "导入", blue "解析". Small neutral note "抖音请使用完整链接". Right header "解析结果" and selection toolbar "已选 2 条" blue "下载所选". Show three media result cards with photo covers, source tag 抖音, fictional author, title and type: vertical mountain camping cover "山野露营日记" 视频, a grid of sea travel pictures "海边的慢时光" 图文, flower macro "风吹花开的瞬间" 实况素材. First two selected using checkboxes. Cards have "查看详情" small actions. Do not show media editing, fabricated quality selector, real production URLs or claims of live verified service. Bottom unobtrusive line inside panel "解析完成后，可在笔记库继续管理".
```

### 3. library-ui.png

```text
Use case: ui-mockup. Create a polished source-informed README desktop product visualization for LinkHarbor. Wide landscape 16:10, high resolution 2048x1280. This is a UI illustration with fictional data, not a real screenshot. One large front-facing Windows desktop window occupies 85% of image; elegant subtle pale blue exterior, soft shadow, crisp readable Chinese, restrained flowing blue light only outside window. App has full-width 48px native titlebar with navigation and Windows window controls (no macOS dots). Below titlebar 220px left sidebar with small abstract blue link icon, exact brand "LinkHarbor", subtitle "笔记工作空间". Navigation exact order: "工作空间", "解析笔记", "搜索笔记", "用户空间", "笔记库", divider, "下载任务", "本地空间"; bottom "账号管理", "设置", "v0.1.0". Light theme canvas #F6F7FB, white panels, fine #E7EAF1 borders, blue #4F6BFF primary, text #242B3D, secondary #6C7485, Microsoft YaHei typography, compact 8px rounded controls. Supported platforms are 小红书, 快手, 抖音. Source labels use restrained coral, amber and cyan respectively. No old names XHS-Go or XHS Desktop. No fabricated publishing, AI writing, chat, auto login, livestream recording, scheduled downloads, or speed limiting features. Kuaishou has no keyword search, favorites or LivePhoto. All images, accounts and values fictional. Avoid real tokens or cookies. Put exact readable footer OUTSIDE window "界面示意 · 示例数据 · 非实际截图". No other exterior marketing copy except requested heading. App should look like a working dense desktop tool, not a marketing infographic. Exterior heading "三种来源，汇入同一个笔记库". Sidebar selected 笔记库. Main header "笔记库". Compact toolbar search "搜索笔记或作者", selectors "全部类型" "最近更新", button "选择". Selection bar "已选 3 条" and blue "下载所选". Six equal compact media cards in 3 columns 2 rows: covers of flowers, mountain camping, seaside town, coffee, sunset and forest; titles 窗边的一束花, 山野露营日记, 小镇的一天, 午后的咖啡, 海边日落时分, 林间散步. Two cards per platform with exact small source badges 小红书 / 抖音 / 快手, fictional author names, type labels 图片 / 视频 / 图集 / 实况素材 as appropriate. Only 小红书 and 抖音 may have live material; 快手 cards only 视频 and 图集. Thumbnail upper area, tidy compact card details lower area, selected checkboxes. Bottom pagination "1 2 3" and "20 条/页". No modal obscures cards.
```

### 4. downloads-ui.png

```text
Use case: ui-mockup. Create a polished source-informed README desktop product visualization for LinkHarbor. Wide landscape 16:10, high resolution 2048x1280. This is a UI illustration with fictional data, not a real screenshot. One large front-facing Windows desktop window occupies 85% of image; elegant subtle pale blue exterior, soft shadow, crisp readable Chinese, restrained flowing blue light only outside window. App has full-width 48px native titlebar with navigation and Windows window controls (no macOS dots). Below titlebar 220px left sidebar with small abstract blue link icon, exact brand "LinkHarbor", subtitle "笔记工作空间". Navigation exact order: "工作空间", "解析笔记", "搜索笔记", "用户空间", "笔记库", divider, "下载任务", "本地空间"; bottom "账号管理", "设置", "v0.1.0". Light theme canvas #F6F7FB, white panels, fine #E7EAF1 borders, blue #4F6BFF primary, text #242B3D, secondary #6C7485, Microsoft YaHei typography, compact 8px rounded controls. Supported platforms are 小红书, 快手, 抖音. Source labels use restrained coral, amber and cyan respectively. No old names XHS-Go or XHS Desktop. No fabricated publishing, AI writing, chat, auto login, livestream recording, scheduled downloads, or speed limiting features. Kuaishou has no keyword search, favorites or LivePhoto. All images, accounts and values fictional. Avoid real tokens or cookies. Put exact readable footer OUTSIDE window "界面示意 · 示例数据 · 非实际截图". No other exterior marketing copy except requested heading. App should look like a working dense desktop tool, not a marketing infographic. Exterior heading "解析之后，统一下载与归档". Override APP WINDOW ONLY to dark theme: canvas #000, panel #111113, elevated #171719, borders #29292C, text #EDEDF0, secondary #A3A3AF, primary #91A2FF, progress teal #63D5D8; exterior remains pale blue. Sidebar active 下载任务 badge 2. Header 下载任务, tabs "全部" "下载中" "已完成". Toolbar "搜索任务", "选择", compact list/grid toggle. Five horizontal task rows with small nature thumbnails, title, fictional author, status and precise thin progress bars: 山野露营日记 下载中 0/1个文件 45% actions 预览 暂停; 小镇的一天 下载中 4/6个文件 72% actions 预览 暂停; 海边的慢时光 已暂停 2/6个文件 33% actions 预览 继续; 窗边的一束花 已完成 8/8个文件 100% actions 预览 打开目录; 海边日落时分 失败 0/1个文件 0% actions 预览 重试. Do not add platform filter tabs or source badges to task rows. Small bottom-right download metrics widget within app bounds, not obscuring task titles: "下载指标", "已连接", "2.4 MB/s", teal sparkline "最近60秒". Footer pagination. No claims of byte-level resume.
```
