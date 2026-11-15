# H.264 / H.265 缩略图解码库完整评估

评估日期：2026-11-13。范围仅为 H.264 与 H.265，不包含其他编码。
生产代码、生产依赖和 provider 顺序均未修改。所有实验在独立 Go module `test-output/codec-evaluation` 中完成。

后续实施记录：按用户要求，生产 H.265 已单独切换到 gen2brain/h265 v0.2.5；H.264 保持 Eyevinn/hi264。本报告的性能和库比较仍是此前隔离评估结果。本次替换继续限制原生 JPEG 为 8-bit YUV420，其他格式使用 FFmpeg 兜底。

## 结论

1. **H.265 优先选择 gen2brain/h265 v0.2.5。** 在本批 HEVC 测试中，关键帧与完整短序列全部逐像素匹配 FFmpeg，覆盖 8/10/12-bit、普通 P/B 帧、4:2:2、4:4:4、多切片/WPP、裁剪和 HDR 编码平面。它有公开的帧尺寸、线程数限制和损坏帧标记，适合替换当前 hi265 的解码职责。
2. **H.264 技术表现优先 goh264，但必须单独决定 LGPL-2.1-or-later 是否符合项目发布方式。** 本批 H.264 全部匹配，覆盖普通 P/B、10-bit、4:4:4、隔行编码平面；本机关键帧解码也比现有 hi264 更快、分配更少。这是技术选择，不是许可合规结论。
3. **若要求继续使用 MIT，保留 hi264 更稳妥；rcarmo/go-264 是候选而非默认必加项。** rcarmo 的 8-bit YUV420 逐行 I/P/B、CABAC、多切片、裁剪样本匹配，但不支持本次 10-bit、4:4:4、隔行样本，关键帧性能未胜过现有 hi264。
4. **FFmpeg 保留最后兜底。** 新库能解码高位深/HDR，不等于当前 JPEG 转换链路能正确显示它们。超界、损坏、无输出和没有通过图像变换验收的格式仍应兜底。

## 固定版本与部署条件

| 库 | 本次固定版本 | Go 要求（该版本 go.mod） | 许可文件 | 依赖与 Windows 结论 |
| --- | --- | --- | --- | --- |
| Eyevinn/hi264 | v0.12.2 | 沿用当前项目 | MIT | 当前生产使用，作为基线 |
| Eyevinn/hi265 | v0.6.2 | 沿用当前项目 | MIT | 当前生产使用，作为基线 |
| gen2brain/h265 | v0.2.5 | 1.26.4 | MIT | 无第三方 Go 模块；本机 Windows amd64、CGO_ENABLED=0、默认与 noasm 构建通过 |
| thesyncim/goh264 | v0.0.0-20260714162114-14b36a2bfcc4 | 1.24 | LGPL-2.1-or-later | 无第三方 Go 模块；本机 Windows amd64、CGO_ENABLED=0 构建及解码通过 |
| rcarmo/go-264 | v0.0.0-20260913215118-afd03f5c69ed | 1.26.2 | MIT | 无第三方 Go 模块；本机 Windows amd64、CGO_ENABLED=0、默认与 purego 构建通过 |

以上版本固定于评估时的模块解析结果；未把 main 分支的较新 Go 要求或功能混入版本结论。gen2brain/h265 v0.2.5 的模块元数据时间为 2026-11-11。没有 DLL 自动下载、运行时 C 库或 CGo 编译要求。

## 实测方法与边界

- 主机：AMD Ryzen 7 5700X 8-Core Processor，Windows amd64，Go 1.27.4；GOMAXPROCS=2，gen2brain HEVC 解码线程设为 1。
- 使用 FFmpeg/libx264/libx265 自主生成 **21 种非纯色测试码流**：11 种 H.264、10 种 H.265。普通序列为 12 帧运动测试图，高分辨率样本为 1 帧。
- 对每个库分别测首个完整访问单元（类似当前独立关键帧缩略图路径）和完整短序列（验证 P/B、重排序及参考帧）。按可见裁剪区域打包原始 YUV，与 FFmpeg 解出的同像素格式数据比较长度、帧数、SHA-256、最大/平均样本误差。
- 共 96 个有效输入的库/模式组合，另有 15 个空输入、仅头部和截断输入探测；补充了缺失 IDR、丢切片、尺寸预算和线程测试。
- 所有通过项的最大样本误差为 0。性能为每个关键帧组合 3 次新 decoder 的中位数；包括 NAL 解析、解码和可见平面打包，不含磁盘读入、访问单元提取、MP4 解封装、色彩转换、JPEG 编码或进程启动。
- 分配量是 Go TotalAlloc 差值/次，**不是 RSS，也不是峰值内存**。样本和次数不足以支持通用吞吐或尾延迟保证。
- 本次使用生成码流，不是用户实际下载的视频库；没有下载并运行完整 JCT-VC 官方语料。未执行 Android/macOS/Linux 或 Windows arm64 实机测试。

## 正确性汇总

| 库 | 独立关键帧：精确匹配/总数 | 完整短序列：精确匹配/总数 |
| --- | --- | --- |
| Eyevinn/hi264 | 8/11 | 0/9 |
| thesyncim/goh264 | 11/11 | 9/9 |
| rcarmo/go-264 | 8/11 | 6/9 |
| Eyevinn/hi265 | 5/10 | 0/8 |
| gen2brain/h265 | 10/10 | 8/8 |

这里的“失败”包含正确拒绝不支持格式；不等同于静默错误画面。hi264 在直接调用的 10-bit 用例中发生 panic；当前生产已有格式预检与 recover，不应绕过这些边界。

| 样本 | 尺寸 / 像素格式 | 首关键帧 / 完整短序列结果 |
| --- | --- | --- |
| 264-baseline | 320x180 / yuv420p | Eyevinn/hi264: 逐像素一致 / 拒绝/错误<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 逐像素一致 / 逐像素一致 |
| 264-main-p | 320x180 / yuv420p | Eyevinn/hi264: 逐像素一致 / 拒绝/错误<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 逐像素一致 / 逐像素一致 |
| 264-high-b | 320x180 / yuv420p | Eyevinn/hi264: 逐像素一致 / 拒绝/错误<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 逐像素一致 / 逐像素一致 |
| 264-slices | 320x180 / yuv420p | Eyevinn/hi264: 逐像素一致 / 拒绝/错误<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 逐像素一致 / 逐像素一致 |
| 264-crop | 318x178 / yuv420p | Eyevinn/hi264: 逐像素一致 / 拒绝/错误<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 逐像素一致 / 逐像素一致 |
| 264-fullrange | 320x180 / yuv420p | Eyevinn/hi264: 逐像素一致 / 拒绝/错误<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 逐像素一致 / 逐像素一致 |
| 264-10bit | 320x180 / yuv420p10le | Eyevinn/hi264: panic / panic<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 拒绝/错误 / 拒绝/错误 |
| 264-444 | 320x180 / yuv444p | Eyevinn/hi264: 拒绝/错误 / 拒绝/错误<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 拒绝/错误 / 拒绝/错误 |
| 264-interlaced | 320x180 / yuv420p | Eyevinn/hi264: 拒绝/错误 / 拒绝/错误<br>thesyncim/goh264: 逐像素一致 / 逐像素一致<br>rcarmo/go-264: 拒绝/错误 / 拒绝/错误 |
| 264-1080 | 1920x1080 / yuv420p | Eyevinn/hi264: 逐像素一致<br>thesyncim/goh264: 逐像素一致<br>rcarmo/go-264: 逐像素一致 |
| 264-4k | 3840x2160 / yuv420p | Eyevinn/hi264: 逐像素一致<br>thesyncim/goh264: 逐像素一致<br>rcarmo/go-264: 逐像素一致 |
| 265-main-b | 320x180 / yuv420p | Eyevinn/hi265: 逐像素一致 / 拒绝/错误<br>gen2brain/h265: 逐像素一致 / 逐像素一致 |
| 265-main10-b | 320x180 / yuv420p10le | Eyevinn/hi265: 拒绝/错误 / 拒绝/错误<br>gen2brain/h265: 逐像素一致 / 逐像素一致 |
| 265-main12-b | 320x180 / yuv420p12le | Eyevinn/hi265: 拒绝/错误 / 拒绝/错误<br>gen2brain/h265: 逐像素一致 / 逐像素一致 |
| 265-422-10 | 320x180 / yuv422p10le | Eyevinn/hi265: 拒绝/错误 / 拒绝/错误<br>gen2brain/h265: 逐像素一致 / 逐像素一致 |
| 265-444 | 320x180 / yuv444p | Eyevinn/hi265: 拒绝/错误 / 拒绝/错误<br>gen2brain/h265: 逐像素一致 / 逐像素一致 |
| 265-wpp-slices | 640x360 / yuv420p | Eyevinn/hi265: 逐像素一致 / 拒绝/错误<br>gen2brain/h265: 逐像素一致 / 逐像素一致 |
| 265-crop | 318x178 / yuv420p | Eyevinn/hi265: 逐像素一致 / 拒绝/错误<br>gen2brain/h265: 逐像素一致 / 逐像素一致 |
| 265-hdr10 | 320x180 / yuv420p10le | Eyevinn/hi265: 拒绝/错误 / 拒绝/错误<br>gen2brain/h265: 逐像素一致 / 逐像素一致 |
| 265-1080 | 1920x1080 / yuv420p | Eyevinn/hi265: 逐像素一致<br>gen2brain/h265: 逐像素一致 |
| 265-4k | 3840x2160 / yuv420p | Eyevinn/hi265: 逐像素一致<br>gen2brain/h265: 逐像素一致 |

## 本机性能与分配

| 库 | 1080p 首关键帧 | 4K 首关键帧 | 4K 每次累计分配 |
| --- | --- | --- | --- |
| Eyevinn/hi264 | 39.6 ms | 148.5 ms | 207.3 MiB |
| thesyncim/goh264 | 14.9 ms | 51.8 ms | 59.5 MiB |
| rcarmo/go-264 | 45.5 ms | 172.3 ms | 132.8 MiB |
| Eyevinn/hi265 | 61.0 ms | 256.0 ms | 363.2 MiB |
| gen2brain/h265 | 32.2 ms | 146.9 ms | 104.9 MiB |

这些数字只比较本次相同输入。禁用汇编后的代表样本像素结果与默认构建一致，但短测试中速度有波动，不能据此声称 SIMD 在所有内容上更快。

## 资源边界与错误语义

### gen2brain/h265

- `Decoder.FrameSizeLimit(n)` 在图片分配前拒绝超出像素预算的序列。把预算设为 1024 后，320×180 用例返回 ErrUnsupported，输出 0 帧，本次累计分配约 5.4 KiB。
- `Decoder.Threads(1)` 可保持现有串行缩略图 gate 的 CPU 边界；默认 0 按 GOMAXPROCS 展开，不应无意采用。
- NAL 输入与图片输出不是一对一：存在重排序，必须处理 `Flush()`。若调用后无图，不能立即判定格式不支持，也不能永久等待。
- **必须检查 Picture.Corrupt。** 去掉 IDR 后仍返回 11 帧且没有错误，11 帧全部标记 Corrupt；丢掉一片后的 12 帧也全部标记 Corrupt。适配器必须拒绝损坏图片，不能只检查 err 和 JPEG 是否可解码。
- 处理 CropX/CropY/CropW/CropH、ChromaFormat、BitDepth/BitDepthC、16-bit 平面、ColorMatrix/ColorTransfer/FullRange。使用完需 Release；释放后不能继续引用其像素。
- 零输入与部分截断可能是“无图且无错误”，缩略图层必须把“最终没有有效帧”转换为可兜底失败。

### goh264

- 支持 Annex B、带 1/2/3/4 字节 NAL 长度的 AVC 与 avcC，适配现有 MP4 解封装较直接；宽色度和高位深像素有独立平面。
- 没有发现对调用者公开的可配置 MaxPixels。源码有内部宏块维度检查和整数溢出检查，但不能替代本项目更小的内存预算。
- 应沿用现有 SPS、样本字节数、NALU 数量预检，并在 in-band 参数更新后重新验证。不能因为换库就删除预检。
- 输入完整码流与逐 AU API 的缓冲/延迟输出语义不同，应使用明确的单次访问单元输入并验证输出；不要在生产一次解码整段视频保留所有帧。

### rcarmo/go-264

- 有 MaxNALBytes、MaxFrameMacroblocks、OutputOrder；把预算设为 4 个宏块时，本次大图用例在图片分配前明确拒绝。
- StreamDecoder 回调输出由调用者持有，适合边解码边选择缩略图；batch API 会保留 Frames，不适合不加限制地处理长视频。
- 8-bit/420/逐行限制清晰，当前不能作为 10-bit HEVC/H.264 扩展的通用方案。

上述候选的同步解码入口均没有 context 参数。可以在 NAL/AU/图片边界检查取消，但不能用“外层 15 秒 context”声称能强制中断正在运行的单次库解码，也不能靠弃置 goroutine 实现硬超时。必要时用受控辅助进程隔离。

## 上游测试证据与未通过项

- gen2brain/h265 解码相关测试筛选：235 个测试/子测试通过，5 个跳过，0 失败；包括 bundled 参考视频、FFmpeg 比较、损坏输入和图片生命周期等。5 个跳过包含一个丢片测试分支与几个 FFmpeg 参考不适用的样本，本次另做了独立丢片探测。**不是完成了 235 个完整官方 conformance 流。**
- gen2brain/h265 损坏引用、多切片/WPP 相关筛选竞态测试通过。
- gen2brain/h265 整个 hevc 包测试 **未全绿**：TestEncodeBitDepth 的 15 个高位深 4:4:4 PCM 编码/外部 FFmpeg 校验子用例失败。这是编码输出与外部参考链路不一致，原因未在本轮归因；不能把它称为所有测试通过，也不能直接推断其解码器错误。
- goh264 根包、internal/h264 和 tests 包测试通过；完整模块测试 **未全绿**：cmd/goh264bench 有 4 个 Windows 相关失败，涉及测试假 ffmpeg 可执行文件及缺文件错误签名分类。实际解码对比及解码包测试未因此失败。
- rcarmo/go-264 的 decode 包测试通过；未把需要外部指定长视频及固定 FFmpeg 版本的历史回归门当作已完成。
- gen2brain 的完整 JCT-VC 测试需要外部 CONFORMANCE_DIR；本轮没有该语料，未独立复现 README 的全标准套件声明。

## 对现有缩略图链路的接入影响

1. **复用容器层。** 继续使用 mp4ff 解析 MP4/MOV/fMP4、读取 avcC/hvcC 和样本。heic.Decode 是 HEIC 图片入口，不是 MP4 视频缩略图入口；视频应调用 hevc.Decoder。本次对比输入是 Annex B，不代表新库的 MP4/fMP4 集成已经验收；尤其 mp4ff 当前配置解析路径限制 4 字节 NAL 长度，goh264 自身支持更短长度也不会自动解除容器层限制。
2. **关键帧与任意时刻分开。** 当前仅解一个同步样本；换完整解码库不会自动获得任意时间点抽帧。若要目标时间画面，需要从目标前一个随机访问点按 DTS 喂完整 AU，以 PTS/重排序选择图片，并限制最大帧数、累计输入与时间预算。
3. **先控制格式放行。** 当前 nativeYUVFrame/转换逻辑写死 8-bit YUV420。10/12-bit、422/444/单色需扩展帧载体与采样，不应把 uint16 截断成 uint8。SDR 降位深与 HDR tone mapping 是独立工作；HDR 原始平面正确不代表 JPEG 色彩正确。隔行图片也需要单独验证显示处理。
4. **保留显示变换。** 裁剪、旋转、像素比例、容器 colr 与 SPS/VUI 的一致处理必须保留；更换库不替代这些步骤。
5. **记录具体解码器。** 诊断中补 decoder_name/版本或稳定标识、bit_depth、chroma_format、corrupt/no_frame 分类，写入现有 metrics 事件；聚合上仍可归为原生提取。这样才可验证新库是否实际减少 FFmpeg 兜底。
6. **避免无差别串联。** 按编码选一个主要解码器，配一个必要兼容路径并最终到 FFmpeg；不要每次同时试所有 H.264/H.265 库，放大 CPU、延迟和错误口径。每个提取任务使用独立 decoder 状态，不能让不同文件共享参数集与参考帧。

## 原生库与系统方案

| 方案 | 价值 | 本项目判断与验证范围 |
| --- | --- | --- |
| Cisco OpenH264 | 原生 H.264，官方列出 Windows 支持 | 文档/源码层面审阅；没有在本轮构建 DLL 或跑同批样本。需 Go ABI 适配和本地库部署，不优先于已验证的 Go 方案 |
| libde265 | 原生 HEVC，Main/Main10/RExt 与高位深覆盖广 | 文档/源码层面审阅，未跑本机性能；需 C API 绑定、发布库文件与许可评估，是可选后备路线 |
| Windows Media Foundation | 系统解码和潜在硬件加速 | 仅文档评估，未实现 COM/MFT 原型；H.265 能力取决于系统/组件，不能作为任意用户机器的唯一保证 |
| FFmpeg 外部进程 | 已有广格式兜底、可用父 context 终止进程 | 保留现有方案；不为单张缩略图改成大规模 CGo/libav 依赖 |

## 建议实施顺序

1. H.265 用 gen2brain/h265 增加受控适配器，首先放行现有 8-bit/420/SDR 关键帧；验证诊断、取消、Corrupt、空输出和缓存后再替换 hi265 默认路径。
2. 添加 10/12-bit SDR、422/444 的有界转换与真视频验收；HDR 和未验证的隔行显示继续走 FFmpeg。
3. H.264 若发布方式接受 goh264 的 LGPL 条件，选择 goh264；若坚持当前 MIT 依赖策略，保留 hi264，只有明确需要普通 P/B 时再考虑 rcarmo。
4. 在真实下载视频上做命中率、耗时和内存回归，再决定是否删除旧库。当前结果支持选择方向，不支持宣称任意视频已覆盖。

## 来源与复现

- [gen2brain/h265](https://github.com/gen2brain/h265)、[固定版本 API](https://pkg.go.dev/github.com/gen2brain/h265@v0.2.5/hevc)、[许可](https://github.com/gen2brain/h265/blob/v0.2.5/LICENSE)
- [goh264](https://github.com/thesyncim/goh264)、[固定提交源码](https://github.com/thesyncim/goh264/tree/14b36a2bfcc4)、[许可](https://github.com/thesyncim/goh264/blob/14b36a2bfcc4/LICENSE)
- [rcarmo/go-264](https://github.com/rcarmo/go-264)、[固定提交](https://github.com/rcarmo/go-264/tree/afd03f5c69ed)
- [Eyevinn/hi264](https://github.com/Eyevinn/hi264)、[Eyevinn/hi265](https://github.com/Eyevinn/hi265)
- [OpenH264](https://github.com/cisco/openh264)、[libde265](https://github.com/strukturag/libde265)、[Media Foundation](https://learn.microsoft.com/en-us/windows/win32/medfound/supported-media-formats-in-media-foundation)

实验脚本：`test-output/codec-evaluation/main.go`、`run.mjs`、`extra.mjs`。
完整数据：`results.json`、`extra-results.json`、`gen265-decode-tests.jsonl`。

从项目根目录运行生成样本与主矩阵：`node test-output/codec-evaluation/run.mjs`。
评估程序在该隔离目录内使用固定 go.mod/go.sum 构建；不需要改动生产 go.mod。

## 补充：oops1/go.264 v1.14.0

按后续要求追加测试，仍使用同一批 H.264 码流。固定版本为 v1.14.0（模块元数据时间 2026-11-10），Go 要求 1.26，BSD-2-Clause 许可，依赖 purego。Windows amd64、CGO_ENABLED=0 构建通过，生产依赖未修改。

- 软件路径关键帧 8/11、完整短序列 6/9 精确匹配 FFmpeg，最大样本误差为 0；覆盖 8-bit YUV420 的 Baseline/Main/High、CAVLC/CABAC、普通 P/B、多切片、裁剪、全范围信号、1080p 和 4K。
- 10-bit、4:4:4、隔行/MBAFF 明确返回 unsupported，因此覆盖没有达到 goh264 的本批 11/11 与 9/9。
- 同一轮复测的 CPU 首帧中位数：1080p，hi264 29.7 ms、go.264 18.0 ms、goh264 12.8 ms、rcarmo 38.5 ms；4K 分别为 116.0、66.1、45.9、155.2 ms。go.264 的 4K 每次累计 Go 分配为 104.3 MiB，hi264 为 207.3 MiB。不同轮次数字有波动，不承诺固定加速比。
- 有 ForceSoftware、MaxFrameMBs、MaxNALBytes 和 EnforceLevel；低尺寸预算的测试在输出帧之前拒绝。当前缩略图若接入，应显式 ForceSoftware=true；默认构造会尝试系统后端，本机大图选择了 mediafoundation-d3d11，但新建 decoder 的 1080p/4K 单帧耗时约 268/274 ms，高于软件路径。
- 在本次 Windows 构建中，go264_nohwaccel 标签没有禁用 Media Foundation 解码，仍选择 mediafoundation-d3d11；该标签文档讨论的是 Linux 后端。Windows 不应靠该标签保证软件路径。
- decoder 包测试/子测试 754 项通过、0 跳过，公开解码/关闭/预算 API 筛选 13 项通过，decoder 包竞态测试通过。这不是整仓编码器、长时 soak 等全部测试的通过声明。

**阻止直接替换的具体问题：丢切片会静默补偿。** 从 4 切片 IDR 中移除一片后，软件路径依然返回 1 张关键帧且 err=nil；与完整参考图相比，有 23,244 个样本不同，最大误差 123。完整序列返回 12 帧，288,272 个样本不同。源码 finishPicture 会调用 conceal；公开 Frame 只有像素、stride、宽高，没有 Corrupt 标记。对同一个缺片输入，现有 hi264 与 goh264 都返回错误。

这对实时远程桌面可能是有意的容错行为，但本项目要求不能把不可信画面缓存为“原生成功”。接入前需要可关闭的错误隐藏/严格解码选项，或者由库返回损坏标记；仅做 JPEG 有效性检查不能发现这类问题。缺少 IDR、空输入、截断输入也已探测，缺 IDR 会报缺参考帧，空输入/仅头部可能无帧无错误。

因此，**它是比 rcarmo 更有吸引力的宽松许可证 H.264 候选，但当前不能无条件替换 hi264。** 如果解决严格输出问题，再考虑用于 8-bit/420 软件主路径；goh264 仍是本次宽格式覆盖最好的技术候选，许可条件另行确认。

来源：[固定版本源码](https://github.com/oops1/go.264/tree/v1.14.0)、[公共 API](https://github.com/oops1/go.264/blob/v1.14.0/go264.go)、[conceal 路径](https://github.com/oops1/go.264/blob/v1.14.0/internal/decoder/decoder.go)、[许可证](https://github.com/oops1/go.264/blob/v1.14.0/LICENSE)。

原始数据：test-output/codec-evaluation/oops-results.json、oops-hardening-results.json、oops-decoder-tests.jsonl、oops-api-tests.jsonl；脚本为 oops.mjs、oops-hardening.mjs。硬件聚合库后续评估见 [hwmediacodec 实测](19-hwmediacodec-evaluation.md)。

## 补充：go-avkit/h264 v0.10.0

按后续要求测试最新版 v0.10.0（模块元数据时间 2026-11-11），使用 Go 1.27.4、Windows amd64、CGO_ENABLED=0。模块要求 Go 1.27.1，依赖 go-avkit/bitstream v0.3.1。根包为 BSD-3-Clause；导入的 go.264 解码器保留 BSD-2-Clause 通知。

### 接口与版本核对

旧版公开文档中的根包只做码流解析；本次真正下载的最新版已经有 **github.com/go-avkit/h264/decoder**，确实能输出像素，不能依据旧的根包索引将它判断为“没有解码器”。

新版 README 和源码注明 decoder 基于 oops1/go.264 v1.12.0（3373a3f）导入，删除原来的内部头部解析器，改用 go-avkit 根包，增加复用。它是该解码器谱系的另一种集成，并不是与 go.264 完全独立的第二实现。软件路径支持逐行 8-bit YUV420、Baseline/Main/High、CAVLC/CABAC 和 P/B；高位深、444、隔行/MBAFF、lossless transform bypass 明确拒绝。

公开接口有 New(Limits)、Decode、Flush、AppendI420。Frame 的平面只保证在下一次 Decode/Flush 前有效，调用者保留时必须先拷贝；本次适配在每次调用后立即打包输出，避免把平面失效误判成库的解码错误。

### 同批正确性与性能

- 原 11 种 H.264 输入：关键帧 8/11、完整短序列 6/9 与 FFmpeg 精确匹配；剩余为 10-bit、444、隔行的正确拒绝。通过项最大样本误差 0。
- 空输入和仅头部可能返回 0 帧且没有错误；截断输入明确报 CABAC 越界；缺失 IDR 报空参考列表。
- 将 MaxFrameMBs 设为 4 后，240 个宏块的样本在输出前报超预算。没有中途 context 取消接口，仍需宿主输入和资源边界。

同一轮重新测量、每次新建软件 decoder、首帧 3 次中位数，包含解码和可见 YUV 打包，不含文件读取、解封装及 JPEG：

| CPU 解码器 | 1080p 首帧 | 4K 首帧 |
| --- | --- | --- |
| 当前 hi264 | 30.0 ms | 116.7 ms |
| go-avkit/h264/decoder | 16.9 ms | 66.1 ms |
| oops1/go.264 v1.14.0 | 17.9 ms | 67.0 ms |
| goh264 | 12.6 ms | 47.4 ms |
| rcarmo/go-264 | 38.4 ms | 154.2 ms |

go-avkit 的 4K 每次累计 Go 分配约 104.3 MiB。这里只证明了当前首关键帧路径，未复现 README 中 45 帧中 GOP 解码的内存复用基准，不能把该基准改进直接套到单张缩略图。

### 发现的两个画面正确性问题

1. **非零裁剪原点处理不正确。** 对原有 x264 High/P/B 码流仅修改 SPS 的 crop_left=8、crop_top=4，参考可见尺寸为 312×176。go-avkit 首帧返回相同尺寸和 err=nil，但有 31,778 个样本不同，最大差异 230；12 帧序列有 393,365 个样本不同，最大差异 234。公开 frameFromPicture 使用 LumaOffset(0,0) 而不是左/上裁剪原点。oops1/go.264 v1.14.0 与 goh264 对同一输入逐像素匹配；hi264 拒绝该输入。不是性能或像素格式差异导致的误判。
2. **丢切片没有错误或损坏标记。** 从四切片 IDR 中删除一片，首帧仍输出且 err=nil，有 23,254 个样本不同，最大差异 247；12 帧有 287,284 个样本不同。Frame 不提供 Corrupt 字段。源码文档明确说，复用平面中未被损坏码流写入的宏块可能保留上一张画面的样本。因此“JPEG 有效”并不能证明缩略图可信。

### 上游测试与未验证范围

根包、公开 decoder、内部 decoder 测试共 1,077 个测试/子测试通过、2 个跳过、0 失败。跳过包括 TestJVTConformance（未设置外部语料目录）和一个 escaping 语料检查。本轮没有下载 ITU-T 全套码流。

上游 README/JVT 测试还明确保留四个已知不通过的标准流：MR2_TANDBERG_E、MR3_TANDBERG_B、MR4_TANDBERG_C、MR5_TANDBERG_C，涉及 MMCO 5 和 frame_num gaps。这里记录的是上游已知清单，本轮未独立复现。不能把单元测试通过解释成完整 H.264 标准兼容。

### 对本项目的结论

**可以列为宽松许可证 CPU 候选，但不建议直接替换现有生产 H.264 路径。** 它的常规速度与 oops1/go.264 接近，覆盖范围没有扩大，同时本轮确认了左/上裁剪错误与丢片静默错误画面。应先修复/适配裁剪，并具备严格图片完整性检查，再讨论默认启用。若要完整 P/B、高位深或隔行覆盖，仍需别的解码实现与显示转换配合。

来源：[固定版本](https://github.com/go-avkit/h264/tree/v0.10.0)、[公开 decoder](https://github.com/go-avkit/h264/blob/v0.10.0/decoder/decoder.go)、[README](https://github.com/go-avkit/h264/blob/v0.10.0/README.md)。

原始数据：test-output/codec-evaluation/avkit-results.json、avkit-crop-results.json、avkit-package-tests.jsonl；复现脚本为 avkit.mjs、avkit-crop.mjs，均在隔离模块，未修改生产依赖。

2026-11-16 后续测试：自研 goavc 的最新固定提交通过了本批六种像素格式、左/顶部裁剪和丢切片拒绝，完整结果与 CPU 首帧优化建议见 [goavc 评估](20-goavc-evaluation.md)。
