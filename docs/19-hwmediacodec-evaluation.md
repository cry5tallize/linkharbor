# hwmediacodec H.264 / HEVC / AV1 实测

评估日期：2026-11-13。固定版本 github.com/shibukawa/hwmediacodec v0.5.1（模块元数据时间 2026-11-02）。本轮只评估解码与缩略图适配，没有接入生产 provider，没有修改生产依赖。

## 结论

**本机通过 NVIDIA NVDEC 实际解出了 H.264、HEVC 和 AV1 的 8-bit 样本，输出与 FFmpeg 可见原始 YUV 精确一致。** 这个库可以作为设备相关的可选硬解后端；它不是跨机器保证可用的纯 Go 软件解码器，也不能直接替代当前全部原生/FFmpeg 路径。

对每张都新建 decoder 的缩略图，初始化开销明显。H.264 当前的软件候选更快；HEVC 1080p 的软件候选也更快，4K 时 NVDEC 在本批样本上才与 gen2brain/h265 的软件结果接近。需要长序列或可复用硬件会话时再单独评估吞吐和池化，不应把长视频 FPS 当作单张缩略图延迟。

## 环境与构建

- Windows amd64，Go 1.27.4，Ryzen 7 5700X，GOMAXPROCS=2。
- 显卡：NVIDIA GeForce RTX 5060；Win32_VideoController 返回驱动版本 32.0.16.2101。另有 Oray 虚拟显示驱动。
- 核心模块要求 Go 1.27.0，toolchain 声明为 go1.27.2；依赖 purego v0.11.1、x/sys v0.48.0、mp4ff v0.59.0。
- 本隔离评估模块沿用项目已有 mp4ff v0.62.1，经 Go MVS 选择该版本；Windows、CGO_ENABLED=0 编译通过，无需部署新的 CGo 库。
- 运行时仍依赖 GPU 驱动和/或系统 codec/MFT。无 CGo 不代表不依赖本机组件。

### CPU 路径核对

上面的 NVDEC 与 Media Foundation 数据都不能称为 CPU 解码测试。v0.5.1 的 Windows Media Foundation 视频 decoder 始终创建 Direct3D 11 device 并附加 DXGI manager；没有硬件设备时，即使设置 WithSoftwareFallback，也明确返回“software decoding is not implemented by this backend”。该共享选项允许某些平台/编码器的软件 fallback，不是强制 CPU 开关。本机加该选项的 H.264 1080p 用例仍通过同一 D3D11 构造路径运行，不计入 CPU 对比。

已实测的 CPU 是独立软件库：Eyevinn/hi264、Eyevinn/hi265、goh264、rcarmo/go-264 和 oops1/go.264 的 ForceSoftware 路径，以及 gen2brain/h265。数值见前面的软件评估及下文首帧成本对照；AV1 软件解码尚未测试。不能因本机 NVDEC AV1 成功就声称没有 GPU 时 AV1 也可用。

## 探测结果与实际可用性

| 后端 | Probe 列出的解码能力 | 实测 |
| --- | --- | --- |
| NVIDIA | H.264、HEVC、AV1；设备 RTX 5060；最大尺寸 8192×8192 | 三种编码的 8-bit/420 样本实际解码成功 |
| Media Foundation | H.264、HEVC；H.264 为 Microsoft H264 Video Decoder MFT，HEVC 为 HEVCVideoExtension | H.264 成功；HEVC 实际创建时失败 |
| Media Foundation AV1 | 未列出 AV1 decoder | 实际创建返回 ErrUnsupported，提示未注册 AV1 decoder/需要 AV1 Video Extension |

Media Foundation HEVC 的具体错误：

```text
no usable decoder MFT:
HEVCVideoExtension: activation failed: HRESULT 0x80073D19
```

不能仅凭这个错误推断扩展根本没安装；本机是“探测能枚举到，实际激活失败”。这说明 **Probe 只适合作为候选能力，必须以实际 NewDecoder/Send/Receive 成功为准**。本轮没有安装或更新系统扩展来改变环境。

默认后端优先 NVIDIA，再尝试 Media Foundation。本轮通过 HWMEDIACODEC_BACKENDS 分别限定 nvidia 与 mediafoundation，防止把默认切换后的结果混在一起。

## 样本、方法与结果

复用前轮 11 种 H.264、10 种 HEVC 生成码流，增加 AV1 Main 8-bit、Main 10-bit、1080p 和 4K 共 4 种 IVF。总共 25 种码流，每个后端各 44 个有效输入/模式组合；普通短序列为 12 帧，高分辨率为 1 帧。

- 分别测首个完整访问单元和完整短序列。
- H.264/HEVC 用库自带 annexb.Reader 拆 AU；AV1 用 IVF Reader，按一个 temporal unit 一包输入。
- 使用默认 display order。按文档处理 Send/Receive/ErrAgain、Flush、io.EOF，每帧 Release。
- 输出 NV12，去除 stride 后拆为可见 I420，与 FFmpeg 相同像素格式参考比较帧数、长度、SHA-256 和样本误差。
- 性能为每次新建 decoder 的三次中位数，包含创建、Send、Flush、Receive、GPU 到 CPU 的库内拷贝及 I420 打包；不含文件读取、AU 拆分、JPEG 编码和进程启动。
- 没有测试用户真实下载视频库，未实测 AMD/Intel、其他操作系统或其他 GPU；错误和未支持格式不会计为通过。

| 编码 | NVIDIA 精确匹配 / 总组合 | Media Foundation 精确匹配 / 总组合 | 主要未通过原因 |
| --- | --- | --- | --- |
| H.264 | 16/20 | 16/20 | 10-bit、4:4:4；NVDEC 明确拒绝，MF 返回 ProcessOutput 错误 |
| HEVC | 8/18 | 0/18 | NVDEC 仅放行 8-bit/420；MF 所有用例都在创建时因扩展激活失败 |
| AV1 | 4/6 | 0/6 | NVDEC 拒绝 10-bit；MF 未注册 AV1 decoder |

所有通过项的帧数和可见 YUV 字节均一致，最大样本误差为 0。

NVIDIA H.264 通过了 Baseline/Main/High、CAVLC/CABAC、P/B、多切片、裁剪、全范围信号、隔行编码平面、1080p 与 4K；隔行输出平面匹配并不表示已经完成适合缩略图显示的去隔行处理。HEVC 通过 Main 8-bit P/B、多切片/WPP、裁剪、1080p 与 4K。AV1 通过 Main 8-bit 320×180 的单帧/短序列以及 1080p、4K。

### 单张首帧成本

| 输入 | NVDEC 首帧总耗时 | 其中创建 decoder | Media Foundation 首帧总耗时 |
| --- | --- | --- | --- |
| H.264 1080p | 103.2 ms | 82.8 ms | 199.0 ms |
| H.264 4K | 119.9 ms | 84.7 ms | 214.6 ms |
| HEVC 1080p | 105.1 ms | 82.8 ms | 创建失败 |
| HEVC 4K | 125.5 ms | 84.3 ms | 创建失败 |
| AV1 1080p | 115.4 ms | 85.0 ms | 不支持 |
| AV1 4K | 136.0 ms | 85.4 ms | 不支持 |

前轮同机软件测试供定位成本：H.264 goh264 1080p/4K 约 12.8/45.9 ms，oops1/go.264 约 18.0/66.1 ms；HEVC gen2brain/h265 为另一批次约 32.2/146.9 ms。不同轮次有波动，不能把这些数字当作跨硬件保证。

12 帧 320×180 短序列，NVDEC H.264/HEVC/AV1 总耗时分别约 125.4/123.4/131.3 ms，其中创建约 106.0/103.1/103.0 ms，说明硬件会话创建成本不可忽略。这个短测试不支持声称长视频极限 FPS。

本轮记录的 Go 分配量不包含 CUDA/Direct3D 的显存、原生堆与驱动内存，不能拿它直接与软件解码器的完整资源成本相比。

## 格式与错误边界

1. **硬件支持不等于库版本放行。** RTX 5060 的存在不能让该版本自动支持所有位深/色度。NVDEC 路径本轮明确拒绝 10-bit H.264、10/12-bit HEVC、4:2:2/4:4:4 HEVC、10-bit AV1。
2. **错误类型不完全一致。** H.264 10-bit/444 在 NVDEC 返回 ErrUnsupported，在 Media Foundation 返回 IMFTransform::ProcessOutput 0x80004005。适配层不能只对 ErrUnsupported 做兜底。
3. **没有硬件时明确失败。** 强制一个不存在的 backend，NewDecoder 返回 ErrUnsupported 而不是伪装成软件成功。生产必须仍有独立软件或 FFmpeg 路径。
4. **无输出未必有错误。** 缺失 IDR 的 H.264/HEVC 在 NVDEC 结束时可能返回 0 帧且 err=nil；缩略图层必须把最终无有效帧视为失败。
5. **丢片时可能静默错误隐藏。** H.264 删掉一个 IDR 切片后，NVDEC 和 MF 都返回 12 帧且没有错误，与完整参考分别有 765,849 / 766,316 个样本不同。HEVC 丢片时 NVDEC 也返回 12 帧且没有错误，有 2,961,840 个样本不同。公共 Frame 没有 Corrupt 标记。对实时播放器这可能是容错策略，但本项目不能仅凭“有像素/有效 JPEG”就声称图片可信。
6. API 接收 context，可在操作边界使用取消；本轮没有证明能强制中断任意正在执行的驱动调用。评估 worker 另有独立进程超时，避免把原生驱动挂起解释为可正常取消。
7. 仍需限制输入样本大小、NAL 数量、SPS 尺寸和累计解码帧数；Probe 的最大硬件尺寸不是本项目应该采用的内存预算。

## 上游专项验证

本机运行 TestProbe、TestDecodeMatchesReference、TestDecodeOrderOption、TestDecodeRGBA、TestDecodeHEVCCodingTools、TestDecodeHEVCOpenGOP 的筛选测试：26 个测试/子测试通过，0 跳过、0 失败。

这验证了本机默认后端上的探测、参考输出、重排序、RGB 输出和部分 HEVC 工具；不是整个模块、所有后端、编码/音频/容器等全部测试的通过声明。尤其不能用默认 NVIDIA 的测试通过，替代本机 Media Foundation HEVC 激活失败的事实。

## 发布与接入判断

- **建议定位为可选硬解 provider。** 对大图、批量视频或可控硬件环境有价值；先测实际机器与实际输入再用，保留熔断和兜底。
- 对当前单张缩略图优先保持纯 Go 软件主路径；若采用硬解池，需要正确清空参数集、参考帧、时间戳和延迟输出，不能直接将不同文件共享同一脏状态。
- 当前软件 JPEG 输入是 planar YUV420，硬解是 NV12。需要有界拆平面或直接支持 NV12 采样，并继续处理 crop/旋转/pasp/色彩；硬解本身不解决这些显示变换。
- Probe 不应随每次卡片刷新执行。可在后台初始化时探测并缓存诊断，真正提取时再处理创建/运行失败。
- **许可待确认。** 在本次下载的 v0.5.1 模块根目录未发现 LICENSE/COPYING，也未找到明确的 SPDX 许可标记。不能把其他纯 Go 库的 MIT/BSD 条件套用到它；正式引入前应核对作者的授权说明。

## 来源与复现

- [项目仓库](https://github.com/shibukawa/hwmediacodec)
- [固定版本](https://github.com/shibukawa/hwmediacodec/tree/v0.5.1)
- [公共 API](https://github.com/shibukawa/hwmediacodec/blob/v0.5.1/hwmediacodec.go)
- [Windows Media Foundation 后端](https://github.com/shibukawa/hwmediacodec/blob/v0.5.1/internal/mediafoundation/backend.go)

隔离程序：test-output/codec-evaluation/cmd/hweval/main.go。
脚本：hw-run.mjs、hw-extra.mjs。
完整结果：hw-probe.json、hw-results.json、hw-extra-results.json、hw-decode-tests.jsonl。

H.264 软件库与前一项 oops1/go.264 的测试见 [软件解码库评估](18-h264-h265-decoder-evaluation.md#补充oops1go264-v1140)。
