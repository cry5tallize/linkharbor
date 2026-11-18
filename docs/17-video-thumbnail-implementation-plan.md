# 视频缩略图纯 Go 优先改造计划

## 1. 决策与范围

### 1.1 已确定方案

视频缩略图优先用已缓存的平台封面；没有可用封面时，才进入 **方案 B：纯 Go 抽帧优先，FFmpeg 兜底**。

```text
小红书 / 快手 / 抖音视频作品解析成功：只记录封面链接
用户确认下载，含视频文件的任务成功创建
    └── 后台复用笔记封面队列下载并缓存该快照的平台封面（WebP）

本地视频缩略图请求
    ├── 命中平台封面：直接返回 WebP，不抽帧
    └── 无可用封面：复用已有抽帧 JPEG 或进入下方兜底
    ↓
纯 Go 路径：MP4/fMP4 解封装 + H.264/H.265 解码
    ├── 成功：输出 JPEG 缩略图
    └── 不支持、解析失败或解码失败
            ↓
        FFmpeg 兜底抽帧
```

组件职责固定为：

| 组件 | 职责 |
| --- | --- |
| `github.com/Eyevinn/mp4ff` | MP4/MOV/fMP4 容器解析、视频轨道和样本提取、同步样本定位、`avcC`/`hvcC` 读取 |
| `github.com/cry5tallize/goavc`（v1.0.4，bc5a5a8） | H.264/AVC 纯 Go 解码，完整 AU 输入、严格拒绝损坏图片 |
| `github.com/gen2brain/h265/hevc`（v0.2.5） | H.265/HEVC 纯 Go 解码，单线程、限制像素、拒绝损坏图片 |
| FFmpeg/FFprobe | 纯 Go 路径无法覆盖时的兼容性兜底，以及保持任意时间点抽帧能力 |
| 项目现有 JPEG/图像处理代码 | YUV 转 RGB、缩放、旋转、像素宽高比处理和 JPEG 输出 |

### 1.2 本计划范围

本计划只处理**已下载到本地的视频缩略图**，对应当前接口：

```text
GET /download-media/{taskID}/{fileID}?thumb=1
```

涉及当前代码：

- `internal/bridge/video_thumbnail.go`
- `internal/bridge/download_thumbnail.go`
- `internal/bridge/download_media.go`
- `internal/bridge/video_thumbnail_windows.go`
- `internal/bridge/video_thumbnail_other.go`

不改变以下行为：

- 视频下载内容本身，不转码、不重新封装。
- `/download-media/{taskID}/{fileID}` 的原始文件访问和 Range 行为。
- 抽帧缩略图仍返回 JPEG；平台封面返回 WebP，前端使用同一个缩略图 URL。
- 单个缩略图生成并发门控、缓存上限和取消语义。
- 设置页的视频缩略图诊断：观测纯 Go原生提取是否命中、何时触发 FFmpeg fallback、最终结果和本次运行统计。

### 1.3 不承诺的行为

H.264 使用 `goavc v1.0.4`（bc5a5a8），H.265 使用 `gen2brain/h265 v0.2.5`。缩略图生成并发限制不变，H.264 decoder 继续使用 `Threads=1`。当前缩略图只取独立同步样本，并只放行 8-bit YUV420；10-bit、非 4:2:0、HDR 和其他编码继续由 FFmpeg 兜底。

这些情况必须进入 FFmpeg fallback，而不是返回一张可能错误的图片。

### 1.4 平台封面与缓存目录

- 从三平台视频详情保留封面候选；兼容旧快照的首张 `images` 封面，实况照片仍走原路径。缓存行为独立于下载任务的「下载视频封面」选项。
- 仅在含主视频文件的下载任务成功创建后异步入队，单条和批量一致。只解析、浏览、预览下载计划或只选文案不会写入视频封面缓存；解析页仍可直接显示平台封面。图文笔记的封面缓存策略不变。
- 封面下载失败不影响解析或媒体下载。视频请求如遇该快照的封面在排队或下载中，最多等 15 秒，不占用抽帧并发位。随后仍无可用封面才走抽帧兜底。新任务复用同一封面时无须再次下载。
- 下载列表、本地作品库和播放器统一读取本地缩略图入口；下载列表静态封面不创建 `<video>`。只有实际打开预览或播放才使用正常视频源。
- 新平台封面：`data/cache/note-covers/<哈希前两位>/<哈希>.webp`，哈希输入为平台编号、空字节和作品 ID。
- 新抽帧缓存：程序目录下 `.cache/video-covers/<哈希前两位>/video-<哈希>.jpg`，保留原有 `video-cover-v5` 文件指纹规则。
- 旧平铺文件仍原位可读，不迁移，不批量补抓；清除笔记封面时同时处理新旧路径。没有现成封面的历史作品仍按需抽帧。

离线回归覆盖三平台封面字段映射、旧快照读取、同一封面重新解析复用、断网重启、无封面/失效/损坏回退以及新旧缓存路径。命中平台封面时，纯 Go 和 FFmpeg 抽帧诊断均为 0 次。未用真实账号发起平台 CDN 请求。

## 2. 当前行为基线

当前 `internal/bridge/video_thumbnail.go` 的行为：

- 从 PATH 查找 `ffmpeg` 和 `ffprobe`。
- 使用 FFprobe 或 FFmpeg读取视频时长。
- 在视频 `10%～90%` 区间稳定随机选择一个时间点。
- 首次抽帧失败后尝试第 0 秒。
- 只取第一个视频轨道。
- 使用视频 display aspect ratio，最长边限制为 640。
- 应用 FFmpeg 识别的旋转元数据。
- 输出并校验不超过 2 MiB 的 JPEG。
- 缓存 key 包含版本、绝对路径、文件大小和修改时间。
- 缩略图请求在单独 gate 中串行处理。
- 请求取消不能污染失败缓存；其他视频失败会暂存一分钟，避免重复启动外部进程。

本次改造必须保留上述 HTTP、缓存、输出大小和失败语义；纯 Go 路径的关键帧选择差异必须在验收记录中明确。

## 3. 进度约定

状态含义：

- `[ ]` 未开始
- `[-]` 进行中
- `[x]` 已完成，并有代码、测试或运行证据
- `[!]` 阻塞，需要记录原因和替代方案

**当前实现进度：** P0～P5 已提交；P5A provider 诊断、bridge snapshot、设置页初版和 P6 缓存/资源硬化已提交；H.264/H.265 纯 Go冒烟、Go 全量测试、前端检查、设置页回归与 Wails Windows 构建已通过；P7 完整样本矩阵和 Windows 实机交互验收仍待完成。

## 4. 阶段任务台账

### P0：方案与依赖冻结

- [x] P0-01 固定 `mp4ff v0.63.0`、`goavc v1.0.4`（bc5a5a8）、`gen2brain/h265 v0.2.5`，验证 Go module 与 Windows 构建兼容性；goavc 版本复测见 [CPU 解码评估](20-goavc-evaluation.md)。
- [ ] P0-02 核对当前下载样本的容器分布：MP4、MOV、M4V、WebM、FLV。
- [ ] P0-03 核对当前下载样本的编码分布：H.264、HEVC、10-bit、HDR、其他编码。
- [ ] P0-04 固定纯 Go 路径的输入契约：MP4/MOV/fMP4、H.264/HEVC、8-bit、4:2:0。
- [ ] P0-05 固定 fallback 触发条件和错误分类，避免纯 Go 失败后静默返回错误画面。
- [ ] P0-06 决定缓存版本号升级策略；纯 Go 关键帧输出与旧 FFmpeg 输出不等价，不能复用旧语义的缓存 key。

**阶段出口：** 依赖版本、支持矩阵、fallback 条件和缓存兼容策略已写入代码注释/测试或本计划的变更记录。

### P1：抽象缩略图生成后端

- [x] P1-01 将当前 `videoThumbnailer` 拆分为纯 Go provider 和 FFmpeg provider，保留同一 `frame(...) ([]byte, error)` 对外行为。
- [x] P1-02 明确 provider 失败类型：不支持、输入损坏、解码失败、超时、取消、输出无效。
- [x] P1-03 纯 Go provider 失败时，取消错误直接返回；其他可 fallback 错误才进入 FFmpeg。
- [x] P1-04 保留 FFmpeg/FFprobe 的 PATH 探测和 Windows 隐藏窗口逻辑。
- [x] P1-05 保留现有超时边界、子进程输出上限、JPEG 校验和失败缓存策略。
- [x] P1-06 保持 `thumbnailCache` 的单一 gate，不让纯 Go 和 FFmpeg 形成双重并发放大。

**阶段出口：** 缩略图 HTTP handler 无需知道当前使用的 provider；provider 选择、fallback 和取消行为有单元测试。

### P2：MP4/fMP4 纯 Go 解封装

- [x] P2-01 使用 `mp4ff` 的 lazy mdat 模式打开视频，避免将整个媒体文件一次性读入内存。
- [x] P2-02 定位第一个可用视频轨道，拒绝缺少完整样本描述的文件。
- [x] P2-03 读取 H.264 `avcC` 的 SPS/PPS。
- [x] P2-04 读取 HEVC `hvcC` 的 VPS/SPS/PPS。
- [x] P2-05 支持 progressive MP4 的样本范围、样本大小和同步样本读取。
- [x] P2-06 支持 fragmented MP4 的 `moof`/`traf`/`trun` 样本偏移、大小和 sample flags。
- [ ] P2-07 使用样本时间和轨道时长选择接近稳定目标位置的同步样本。
- [ ] P2-08 对 `avc1`/`avc3`、`hvc1`/`hev1` 的参数集缺失情况做明确失败分类。
- [ ] P2-09 对 WebM、FLV、未知容器返回可 fallback 的“不支持容器”错误，不尝试把整文件直接交给 codec decoder。
- [ ] P2-10 对异常偏移、超大样本、整数溢出和损坏 box 做有界失败处理。

**阶段出口：** 能从 progressive/fMP4 fixture 中提取目标视频样本和 codec configuration；不能解码时错误可被上层识别为 fallback 条件。

### P3：H.264/H.265 纯 Go 解码

- [x] P3-01 根据 `avcC`/`hvcC` 和 sample entry 选择 H.264 或 HEVC decoder。
- [x] P3-02 将 MP4 length-prefixed NALU 正确拆分；不能把完整 MP4 文件直接传给 decoder。
- [x] P3-03 为 H.264 样本补齐 SPS/PPS，以完整 Annex-B AU 调用 goavc SendPacket，Flush 排空后复制并释放输出帧。
- [x] P3-04 为 HEVC 样本补齐 VPS/SPS/PPS，逐 NAL 调用 `gen2brain/h265`，Flush 延迟图片并检查 Corrupt；裁剪复制后释放 decoder 图片。
- [x] P3-05 首版只把可独立解码的 IDR/CRA 同步样本作为稳定纯 Go 路径；不主动假设普通 P/B 帧可解码。
- [x] P3-06 如果 decoder 报告真实运动 P/B、不支持 bit depth/chroma、参数集或 slice 错误，返回 fallback 错误。
- [x] P3-07 禁止把“解码成功但画面不可信”当作成功；无法确认帧完整性时必须 fallback。
- [x] P3-08 限制解码帧宽高、像素数量、样本大小和单次 CPU/时间预算，避免损坏媒体造成资源消耗。

**阶段出口：** H.264 和 HEVC fixture 能生成可校验的 YUV/图像；损坏、无输出或不支持的帧类型不会返回伪造封面。

### P4：图像变换与 JPEG 输出

- [x] P4-01 将 decoder 输出的 YUV420 帧转换为 RGB 或 `image.Image`。
- [x] P4-02 按 `pasp` 和轨道显示尺寸计算 display aspect ratio。
- [x] P4-03 读取并处理 `tkhd.Matrix` 旋转；至少覆盖 0/90/180/270 度。
- [ ] P4-04 根据 `colr` 或可靠的 codec metadata 选择色彩空间和范围；未知时使用明确、可测试的默认值。
- [x] P4-05 将最长显示边缩放到 640，保持当前输出尺寸约束。
- [x] P4-06 使用当前 JPEG 质量和 2 MiB 输出上限；超限或无效 JPEG 必须 fallback 或失败。
- [x] P4-07 验证竖屏、非方形像素、旋转视频的最终方向和宽高。

**阶段出口：** 纯 Go JPEG 的方向、比例、尺寸和解码有效性通过图像断言与人工查看。

### P5：FFmpeg fallback 接入

- [x] P5-01 纯 Go 成功时不启动 FFmpeg/FFprobe。
- [x] P5-02 纯 Go遇到不支持容器、编码、位深、色度格式、帧类型、参数集或解码错误时进入 FFmpeg。
- [x] P5-03 请求取消、应用关闭或父 context 超时不启动新的 fallback 子进程。
- [x] P5-04 FFmpeg 不存在时，纯 Go能成功的样本仍返回缩略图；纯 Go也失败时返回原有 unavailable 语义。
- [x] P5-05 fallback 继续使用当前随机时间点和第 0 秒重试行为，避免普通运动视频的封面质量退化。
- [x] P5-06 区分“纯 Go不支持但 fallback 成功”和“两个 provider 都失败”，便于后续统计覆盖率。
- [x] P5-07 不将含有用户路径或媒体内容的命令行输出写入日志。

**阶段出口：** 支持矩阵中的纯 Go样本不依赖 FFmpeg；复杂样本仍能通过 FFmpeg 保持原有结果。

### P5A：缩略图 provider 可观测性与设置页

- [x] P5A-01 为每次缩略图生成记录 provider 尝试和最终结果：`pure_go`、`ffmpeg` 或 `none`。
- [x] P5A-02 记录纯 Go尝试数、成功数、因不支持进入 fallback 的次数、FFmpeg 尝试数、FFmpeg 成功数、最终失败数和取消数。
- [x] P5A-03 记录 fallback 原因分类：容器不支持、编码不支持、位深/色度不支持、缺少参数集、样本/box 解析失败、decoder 失败、输出校验失败和其他错误；不记录原始媒体内容。
- [x] P5A-04 记录纯 Go耗时、FFmpeg耗时、总耗时、输出字节数和最近结果；耗时使用持续时间，不当作时间戳展示。
- [x] P5A-05 增加有界的进程内诊断状态：计数器加最近结果 ring buffer；不把媒体路径、签名 URL、Cookie、FFmpeg 完整命令或 stderr 持久化到数据库。
- [x] P5A-06 增加设置页视频缩略图诊断区域，展示纯 Go命中数、FFmpeg fallback 数、最终失败数、fallback 率、平均/最近耗时和当前 FFmpeg 可用性。
- [x] P5A-07 在设置页展示最近有限条结果：时间、容器、codec、首选 provider、最终 provider、结果、fallback 原因、耗时和输出大小；路径和原始错误内容只显示脱敏后的错误分类。
- [x] P5A-08 增加 bridge 查询接口返回诊断快照；读取快照不能触发媒体读取、解码、FFmpeg 进程或网络请求。
- [x] P5A-09 纯 Go成功、纯 Go失败后 FFmpeg成功、两者都失败和请求取消分别产生可区分的 UI 状态，不能把 fallback 成功显示成纯 Go成功。
- [x] P5A-10 统计更新必须线程安全、有界且不阻塞缩略图生成；设置页关闭或未打开时仍正常统计。
- [x] P5A-11 应用重启后清空本次运行统计；历史累计从独立 `metrics.sqlite` 恢复，卡片明确区分两个范围（持久化扩展见第 13 节）。
- [x] P5A-12 设置页只提供观测，不提供未经验证的“强制纯 Go”或“强制 FFmpeg”生产开关；如需手动诊断，另建受控测试动作并记录结果。

**阶段出口：** 每次缩略图请求都能区分纯 Go成功、FFmpeg fallback成功和最终失败；设置页能读取有界快照并展示触发原因，读取诊断不触发新的媒体处理。

#### 设置页展示契约

指标监控 Tab 新增“视频缩略图”诊断区域，通过 bridge 读取快照，随监控页自动刷新与可见性控制，不在设置页直接访问文件或启动 provider。

展示内容：

- **运行环境**：纯 Go 提取能力已启用、FFmpeg 是否在 PATH、FFmpeg 版本是否可读取；不展示完整本地路径。
- **累计计数**：纯 Go尝试、纯 Go成功、进入 FFmpeg fallback、FFmpeg成功、最终失败、取消。
- **比例与耗时**：fallback 率、纯 Go成功率、最近一次总耗时、纯 Go平均耗时、FFmpeg平均耗时；样本数不足时显示“暂无数据”，不填零伪造结果。
- **最近结果**：最近有限条 provider 结果，至少包含时间、容器、codec、最终 provider、状态、fallback 原因、耗时和输出大小。
- **状态标签**：`纯 Go成功`、`FFmpeg兜底成功`、`两者失败`、`已取消`；不能只显示“成功”而隐藏实际 provider。

数据契约要求：

- 诊断快照只返回枚举、计数、持续时间、有限字符串和脱敏错误分类。
- 不返回媒体绝对路径、签名 URL、Cookie、完整命令行、FFmpeg stderr 或原始 decoder 错误中的媒体内容。
- ring buffer 长度固定并有上限；快照读取不清空计数、不改变命中率、不触发新的缩略图请求。
- 「本次运行」为当前进程生命周期数据，应用重启后清零；「历史累计」持久化，跨重启保留，两者分别标注。
- 首版不增加生产环境的 provider 强制切换开关，避免用户把不支持样本强制送入错误路径。

设置页验收重点：

- 纯 Go样本生成缩略图后，计数和最近结果显示为“纯 Go成功”。
- 普通运动视频触发 FFmpeg 后，计数分别显示一次纯 Go尝试、一次 fallback、一次 FFmpeg成功。
- 两个 provider 都失败时显示“两者失败”和分类原因。
- 读取设置页或刷新诊断不会重新生成缩略图，也不会增加 provider 尝试数。
- 关闭设置页后继续生成缩略图，重新进入设置页仍能看到本次进程累计数据。

### P6：缓存、HTTP 和生命周期验证

- [x] P6-01 升级缓存 key 版本，避免旧 FFmpeg 缩略图与新纯 Go 关键帧语义混淆。
- [x] P6-02 验证相同文件的并发 thumbnail 请求只生成一次。
- [x] P6-03 验证取消的请求不会写入永久失败缓存。
- [x] P6-04 验证非取消失败按当前策略短暂缓存，避免反复启动 FFmpeg。
- [x] P6-05 验证文件替换但大小/文件名相同会因修改时间或版本变化重新生成。
- [x] P6-06 验证 `GET`、`HEAD`、404、跨任务文件隔离和原始 Range 访问不受影响。
- [x] P6-07 验证 runtime 关闭时没有残留 decoder、文件句柄或 FFmpeg 子进程。

**阶段出口：** 现有 `download_media` handler 回归测试和新增视频缩略图测试全部通过。

### P7：真实样本与 Windows 验收

- [ ] P7-01 使用 `hi264` 生成的 H.264 MP4/fMP4 fixture 验证 progressive、fragmented、IDR 和 P-Skip。
- [ ] P7-02 使用 `hi265` 生成的 HEVC MP4/fMP4 fixture 验证 progressive、fragmented、IDR 和 CRA。
- [ ] P7-03 使用真实 H.264/H.265 运动视频验证纯 Go fallback，不允许错误画面冒充成功。
- [ ] P7-04 验证 10-bit、4:2:2/4:4:4、缺失参数集、损坏 box、无视频轨道和无同步样本。
- [ ] P7-05 验证 WebM/FLV/MOV 等容器的纯 Go/fallback 分流。
- [ ] P7-06 验证旋转、`pasp`、HDR/色彩 metadata 样本。
- [ ] P7-07 在 Windows 构建并启动桌面应用，确认纯 Go 路径不弹控制台窗口。
- [ ] P7-08 在无 FFmpeg PATH 的环境中验证纯 Go支持矩阵；在有 FFmpeg 的环境中验证 fallback。
- [ ] P7-09 记录纯 Go命中率、fallback 率、缩略图耗时、CPU、峰值内存和 JPEG 大小。

**阶段出口：** Windows 实机验收完成，支持矩阵、性能数据和已知限制更新到本文档。

## 5. 支持矩阵

首版计划目标：

| 场景 | 纯 Go | FFmpeg fallback | 结果要求 |
| --- | ---: | ---: | --- |
| progressive MP4 + H.264 8-bit 4:2:0 + IDR | 必须 | 可用 | 纯 Go成功 |
| fMP4 + H.264 8-bit 4:2:0 + IDR | 必须 | 可用 | 纯 Go成功 |
| progressive MP4 + HEVC 8-bit 4:2:0 + IDR/CRA | 必须 | 可用 | 纯 Go成功 |
| fMP4 + HEVC 8-bit 4:2:0 + IDR/CRA | 必须 | 可用 | 纯 Go成功 |
| 普通 H.264 P/B 运动帧 | 不保证 | 必须 | fallback成功或明确失败 |
| 普通 HEVC P/B 运动帧 | 不保证 | 必须 | fallback成功或明确失败 |
| 10-bit / 4:2:2 / 4:4:4 | 不支持 | 必须 | 不返回错误画面 |
| WebM / FLV | 不支持 | 视 FFmpeg | 不影响其他容器 |
| 缺失/损坏 `avcC`/`hvcC` | 不支持 | 必须尝试 | 明确记录失败原因 |
| 旋转和 `pasp` | 必须处理 | 已有 | 最终方向/比例正确 |
| 无 FFmpeg 环境下的纯 Go支持样本 | 必须 | 不可用 | 缩略图仍可用 |

说明：纯 Go 路径首版选择接近目标位置的可独立解码同步帧，不承诺与 FFmpeg 在普通视频上的精确时间点一致。普通视频的任意时间点抽帧由 FFmpeg fallback 负责。

## 6. 失败与 fallback 规则

### 6.1 可以 fallback 的错误

- 容器不是 MP4/ISO-BMFF，或容器类型未实现。
- 找不到视频轨道。
- 视频编码不是 H.264/HEVC。
- `avcC`/`hvcC` 不完整。
- 10-bit、非 4:2:0 或其他 decoder 不支持的 profile/feature。
- 样本不是可独立解码的同步帧。
- decoder 返回真实 P/B 运动、slice 或参数集错误。
- 旋转、像素宽高比或色彩 metadata 超出纯 Go 首版处理范围。
- MP4 box、样本偏移或样本大小无法安全解析。

### 6.2 不应 fallback 的错误

- 父 context 已取消。
- 应用正在关闭。
- 已超过整体缩略图 deadline。
- 文件路径权限错误或文件已删除。
- 输出目录/缓存目录明确不可写。

这些错误应直接返回，避免取消请求或本地错误再次启动外部进程。

### 6.3 安全要求

- 不通过 shell 拼接 FFmpeg 命令。
- 保持 `exec.CommandContext` 参数数组调用。
- 保持协议白名单和子进程输出上限。
- 对 MP4 box 长度、样本大小、偏移计算使用有界整数检查。
- 对解码帧像素数量设置上限。
- 不把 Cookie、签名 URL 或完整本地路径写入错误日志。
- fallback 只使用已经通过下载任务归属校验的本地文件。

## 7. 测试与验证计划

### 7.1 单元测试

- [ ] MP4 视频轨道选择。
- [ ] `avcC`/`hvcC` 参数集读取。
- [ ] progressive 样本范围读取。
- [ ] fMP4 `trun` 偏移和样本大小计算。
- [ ] 同步样本选择和目标时间映射。
- [ ] H.264/H.265 provider 选择。
- [ ] 不支持输入错误分类。
- [ ] fallback 触发和取消不触发规则。
- [ ] 旋转、`pasp` 和输出尺寸。
- [ ] JPEG 有效性、尺寸和输出大小上限。
- [ ] cache key 版本、命中和失败缓存。
- [ ] provider 计数、fallback 原因、结果状态和持续时间统计。
- [ ] ring buffer 有界、快照读取不触发处理且不清空统计。
- [ ] 应用重启后诊断统计清零，快照明确标识当前进程生命周期。


### 7.2 集成测试

- [ ] `DownloadMediaHandler` 视频 `thumb=1` 成功返回 JPEG。
- [ ] 纯 Go成功时没有启动 FFmpeg。
- [ ] 纯 Go失败时 FFmpeg fallback成功。
- [ ] FFmpeg 不存在时纯 Go成功样本仍可返回。
- [ ] 两个 provider 都失败时返回 404/unavailable，不返回损坏 JPEG。
- [ ] 并发请求只进行一次实际生成。
- [ ] 取消请求后后续请求仍可正常生成。
- [ ] 原始视频 Range 请求不受影响。
- [ ] 设置页显示纯 Go成功、FFmpeg 兜底成功、两者失败和取消四种结果。
- [ ] 设置页刷新诊断只读取 snapshot，不增加 provider 尝试数，不读取媒体文件，不启动 FFmpeg。
- [ ] 普通运动视频触发 fallback 后，设置页能同时显示纯 Go尝试、fallback 原因和 FFmpeg最终结果。
- [ ] 设置页不展示完整路径、签名 URL、Cookie、完整命令行或原始 stderr。
- [ ] 关闭设置页后继续生成缩略图，重新进入仍能读取本次运行累计统计。


### 7.3 推荐验证命令

实现后按以下顺序执行，避免一开始只跑全量测试而无法定位问题：

```text
go test ./internal/bridge/...
go test ./internal/media/...
go test ./...
go build ./...
pnpm check
pnpm build
```

Windows 运行验收还需要：

```text
启动桌面应用
打开已下载的 H.264/H.265 视频预览
观察 thumb=1 请求与实际 JPEG
在 PATH 有/无 FFmpeg 的环境分别重复
```
- 设置页打开“视频缩略图诊断”，确认 provider 可用性、累计计数、fallback 率、耗时和最近结果。
- 分别触发纯 Go成功、FFmpeg 兜底成功和两者失败，确认 UI 状态与后端诊断快照一致。
- 关闭并重新打开设置页，确认不会因为读取诊断而重新生成缩略图。
- 重启应用，确认页面明确显示统计已从新的进程生命周期开始。

## 8. 性能目标

首版只建立可测量基线，不提前硬编码不可靠的绝对阈值：

- 纯 Go 路径不启动外部进程。
- 单个缩略图仍由现有 gate 串行限制。
- 不读取完整视频到一个大 `[]byte`；优先使用 lazy mdat 和按样本读取。
- 缩略图输出最长边不超过 640。
- 输出 JPEG 不超过 2 MiB。
- 记录纯 Go成功率、fallback 率、平均/95 分位耗时、峰值内存。
- 与当前 FFmpeg 路径比较同一批样本的封面方向、尺寸、耗时和资源使用。

如果纯 Go路径在高分辨率样本上造成明显 UI 阻塞，优先缩短纯 Go尝试范围并 fallback，不增加无界 goroutine 或无界缓存。

## 9. 交付顺序

1. [ ] P0 冻结依赖、样本分布和支持矩阵。
2. [ ] P1 抽象 provider 和 fallback，不改变现有 FFmpeg 输出。
3. [ ] P2 接入 `mp4ff`，只完成安全样本提取。
4. [ ] P3 接入 `hi264`/`hi265`，先覆盖 IDR/CRA。
5. [ ] P4 完成 YUV、旋转、比例和 JPEG 输出。
6. [ ] P5 接入 fallback 和错误分类。
7. [ ] P5A 接入 provider 诊断、bridge snapshot 和设置页可观测性。
8. [ ] P6 补齐缓存、handler、生命周期回归。
9. [ ] P7 通过真实样本和 Windows 验收后，才标记本计划完成。


## 10. 已知风险与处理决定

| 风险 | 影响 | 处理决定 |
| --- | --- | --- |
| H.264/HEVC 当前只取同步样本 | 不能直接覆盖任意目标时间点 | 关键帧优先；缺参考帧、Corrupt、失败/复杂样本交 FFmpeg |
| MP4 不是裸码流 | codec decoder 无法直接读取 | 保留 `mp4ff`，不自行重写 MP4 parser |
| WebM/FLV 不属于 MP4 | 纯 Go不适用 | 直接 fallback FFmpeg |
| 10-bit/HDR/非 4:2:0 | decoder可能拒绝 | 明确 fallback，不返回伪造图片 |
| 旋转和 `pasp` | 纯 Go输出方向可能错误 | P4显式读取和处理 metadata |
| 纯 Go CPU/内存较高 | 预览卡顿 | 保留 gate、尺寸/时间上限和性能采样 |
| 纯 Go关键帧与 FFmpeg随机帧不同 | 视觉结果变化 | 记录为方案 B 的明确行为差异，不伪称等价 |
| provider fallback 造成重复解码 | 延迟增加 | 只在可恢复的不支持错误上 fallback；取消不 fallback |

## 11. 参考资料

- [mp4ff](https://github.com/Eyevinn/mp4ff)
- [hi264](https://github.com/Eyevinn/hi264)
- [hi265](https://github.com/Eyevinn/hi265)
- [hi264 MP4 解码实现](https://github.com/Eyevinn/hi264/blob/v0.12.2/cmd/hi264dec/main.go)
- [hi265 MP4 解码实现](https://github.com/Eyevinn/hi265/blob/v0.6.2/cmd/hi265dec/main.go)
- [当前视频缩略图实现](../internal/bridge/video_thumbnail.go)
- [当前媒体预览 handler](../internal/bridge/download_media.go)

## 12. 变更记录

| 变更 | 内容 |
| --- | --- |
| 初始版本 | 确定方案 B：纯 Go 优先，FFmpeg 兜底；本文件只定义实施计划，不代表代码已修改 |
| 可观测性补充 | 增加设置页 provider 诊断、纯 Go/FFmpeg 触发结果、fallback 原因、进程内统计和验收清单；实现进度仍为未开始 |
| 首轮实现 | 已完成 provider 链、MP4/fMP4 样本提取、H.264/H.265 纯 Go解码、JPEG 显示变换、FFmpeg fallback 和设置页诊断初版；后续继续补齐安全边界、平均耗时、codec 诊断与 P6/P7 验收 |
| P6 硬化 | 缓存 key 升级为 v2，增加 JPEG 输出校验、样本/像素资源上限、fallback 原因分类、平均耗时和 FFmpeg 版本观测；H.264/H.265 生成样本冒烟通过，完整 P7 验收仍未完成 |
| P6 回归补充 | 增加视频失败缓存与取消不缓存回归测试；P6 仍剩 runtime 关闭资源验收，P7 完整样本和 Windows 实机验收未完成 |
| P7 初步验证 | 使用 hi264/hi265 生成的 H.264/H.265 MP4 样本完成纯 Go路径冒烟；`wails3 build` 通过；真实运动视频 fallback、完整 progressive/fMP4 矩阵和桌面实机交互仍待验收 |
| Codec 观测 | provider 诊断最近结果增加 H.264/HEVC codec 标签；设置页展示 codec、FFmpeg 版本与平均耗时，前端类型检查通过 |
| Fallback 安全 | 使用 FFmpeg 生成的 H.264 10-bit 样本验证 hi264 decoder panic 被转换为 fallback，FFmpeg 兜底成功；不支持输入不会崩溃进程 |
| 诊断持久化与质量复查 | 卡片统一移至指标监控，重做主题与信息层级；独立 metrics.sqlite 保存累计与有界明细；补齐原生资源、色彩、取消和结果口径检查，增加真实视频与持久化回归 |
| H.265 解码器替换 | 使用 gen2brain/h265 v0.2.5 替换 Eyevinn/hi265；H.264 继续用原库。HEVC 增加单线程、像素预算、Corrupt/空输出/多图片拒绝、裁剪与内存所有权处理；缓存版本升级 v4。10-bit 等格式继续兜底 |

## 13. 诊断持久化与代码质量复查

本轮覆盖原生提取质量、指标监控卡片和诊断历史持久化；P5A 阶段“仅进程内、不保存诊断”的初版设计由本节替代。数据库、队列、保留和 UI 口径详见 [运行指标监控](13-runtime-monitoring.md#视频缩略图诊断)。

- [x] 删除常规设置卡片，指标监控仅挂载一份诊断。
- [x] 本次运行/历史累计切换、结果占比分布、按样本数计算平均耗时、最近结果展开、提取环境、错误和保存状态。
- [x] 明暗主题、窄布局和空状态的浏览器截图检查；刷新失败保留旧数据，关闭自动刷新、隐藏页面、卸载停止轮询。
- [x] 独立 `metrics.sqlite` 迁移、事务提交、去重、启动恢复、30 天/10,000 条明细上限、后台写入和关闭排空；业务库故障域分离。
- [x] 原生预检限制容器非 mdat 元数据总量 16 MiB、顶层 box 数量 4096、样本 64 MiB、NALU 数量 4096；检查样本偏移、大小和解码前 SPS。
- [x] SPS 限制单边 8192、总像素 16,777,216，仅接收 8-bit YUV420；超界、HDR 和不支持的色彩格式进入 FFmpeg。
- [x] 使用 SPS/VUI 和容器 `colr` 元数据处理色彩矩阵与范围；BT.709 与 BT.2020 使用各自系数。ICC 配置不做未经验证的近似转换。
- [x] 直接从 YUV 采样到最长边 640 的目标图，再旋转和编码；像素比例不会先分配超大拉伸图。缓存版本升级至 v3，旧颜色/缩放结果不复用。
- [x] codec 从单次提取返回，移除 provider 可变共享字段；总耗时使用单调时钟，毫秒保留小数。
- [x] 取消/超时停止兜底且不污染失败缓存；缓存写失败只记最终失败，不同时记成功。
- [x] 仓库提交自主生成的 H.264、HEVC、fMP4 小样本，测试本身不依赖本机 FFmpeg；覆盖 malformed box、极端 pasp、NALU 上限、色彩元数据、缓存命中和结果口径。

当前解码库的 `DecodeNALUs` 是没有 context 参数的同步调用：取消在解封装/解码阶段边界与目标图采样循环检查；15 秒是协作式预算，不能强制打断正在运行的单次库解码。不会通过丢弃 goroutine 伪造超时。硬隔离和完整外部视频格式矩阵属于后续范围，不能把本轮测试解释为任意视频兼容保证。

本轮验证（2026-11-13）：Go 全量测试（`-p 1`）、相关 bridge/thumbnailmetrics/storage/app 竞态测试、`go vet ./...`、`pnpm check`、设置页与诊断卡片 16 项测试、前端生产构建和 `wails3 build` 通过。浏览器检查浅色、深色、窄布局和空状态，无页面横向溢出。前端全量测试 152/153 通过，下载列表视图恢复用例失败；该用例在原提交 `cbbc37a` 的独立前端副本也复现相同失败，本轮未修改下载列表。

H.265 替换专项：Go 全量测试、bridge 竞态测试、静态检查和 Windows 生产构建通过。新增 HEVC MP4/fMP4、带显示重排的同步样本、可见 YUV 哈希、裁剪原点、丢片拒绝、10-bit 兜底、取消与图片内存所有权回归；H.264 继续使用原来的 hi264 v0.12.2。
