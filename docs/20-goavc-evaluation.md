# goavc CPU 解码评估与版本复测

## v1.0.1.rc1：首帧耗时下降约 21%，正确性保持

复测日期：2026-11-16。标签 `v1.0.1.rc1` 指向提交 **6af0bec86e593ac320fa80b7f29098684df50c83**；本轮固定该提交，Go 模块记录为 `v1.0.2-0.20261115192221-6af0bec86e59`。旧版二进制保留为 `0d89f0f`，没有用新版本覆盖旧版本再作比较。

**这次优化有效：新旧交替测量的 1080p、4K 首帧耗时分别下降 21.3%、20.7%。六种像素格式、裁剪与坏帧拒绝没有退步。** 与同轮 hi264 的首帧结果已接近，作为后续 H.264 候选比上一版更有说服力。

### 新旧版本交替对比

Windows amd64、Go 1.27.4、Ryzen 7 5700X、CGO_ENABLED=0、GOMAXPROCS=2、decoder 单线程；沿用完全相同的输入和适配器。每项 5 轮独立进程，奇偶轮交换新旧先后顺序，取中位数。每次新建 decoder，包含 AU 适配、解码与 YUV 打包，不计进程启动、文件读取和 JPEG。

| 输入 | 旧版 0d89f0f | rc1 6af0bec | 耗时下降 |
| --- | --- | --- | --- |
| 1080p 首帧 | 41.90 ms | 32.98 ms | 21.3% |
| 4K 首帧 | 159.61 ms | 126.53 ms | 20.7% |

同一轮重新测的 hi264 为 31.66/130.59 ms，goh264 为 12.50/49.97 ms（1080p/4K，单进程内 5 次中位数）。因此 rc1 已接近 hi264；不能把跨轮次旧表的 37.2/141.7 ms 直接拿来计算本次改善幅度。

交替测量中，新旧版本的每次 Go 累计分配基本相同：1080p 约 27.9 MiB，4K 约 108.6 MiB。这次主要改善了运算路径，未观察到相应的分配量下降。这一口径是每进程单次解码，与首轮每进程 5 次平均分配的 25.5/99.1 MiB 不混用。

### 正确性与回归

- 沿用 15 种输入，关键帧 **15/15**、短序列 **13/13** 逐像素匹配 FFmpeg，最大样本误差 0。
- 包括 420/422/444 的 8/10-bit、P/B、多切片、MBAFF、普通裁剪和左/顶部裁剪。
- 截断、缺失 IDR、丢切片仍明确报错；头部无 VCL 仍报错，空输入无输出。
- 帧尺寸预算仍返回 ErrResourceLimit。
- 默认构建、纯标量构建和直接 AU 代表样本均匹配参考，包含 10-bit/444 和 1080p/4K。
- 完整库测试：25 个包通过，**7,305 个测试/子测试通过，78 个跳过，0 失败**。
- 自建帧持有、Clone、损坏后恢复与五类预算回归：**8 项通过，race 模式通过**。
- 静态检查与 Windows 无 CGo 构建通过。

代码差异集中在 deblock 调度、prepared edge、滤波算术与 SIMD 调度，并增加了对应回归。报告后面的 28% 去块滤波占比是首轮 `0d89f0f` 的 profile，不能当作 rc1 的当前占比。

版本标签建议使用 Go 标准预发布形式，例如后续 `v1.0.2-rc.1`。`v1.0.1.rc1` 不是标准语义化版本，本次通过标签解析出的精确提交固定测试，避免 `@latest` 仍落到已有稳定版 `v1.0.1`。

原始结果位于 `test-output/codec-evaluation`：`goavc-v1.0.1.rc1-results.json`、`goavc-rc1-tests.jsonl`、`goavc-rc1-contract-tests.jsonl`、`goavc-rc1-extra-results.json`。交替对比脚本为 `goavc-compare.mjs`，运行命令：`node test-output/codec-evaluation/goavc-compare.mjs v1.0.1.rc1 evaluator-goavc-rc1.exe`。

## 首轮记录：0d89f0f

评估日期：2026-11-16。测试仓库为 `github.com/cry5tallize/goavc`，固定提交 **0d89f0fa2bbbddd5eaeb1865a634c4dcb24a06c4**，Go 模块版本 `v0.0.0-20261115181924-0d89f0fa2bbb`。这是修复 module/import 路径后的版本，正常 `go get`、Windows 无 CGo 构建通过。

### 首轮对缩略图的判断

**这批输入的格式覆盖、裁剪和损坏输入处理表现良好，主要短板是 CPU 首帧耗时。** 它正确解出了此前几个宽松许可证候选不支持的 10-bit、422/444 和本批 MBAFF 输入；左/顶部裁剪、丢片拒绝也通过。MIT 许可和仅标准库的运行时依赖使它值得继续作为 H.264 候选。

对当前单张缩略图，建议先保留生产 hi264，优先优化 goavc 的首帧热点。当前常见 1080p/4K 首帧比 hi264 慢约 30%/22%，但每次 Go 累计分配约少一半。需要扩展 10-bit、422/444 等能力时，这个正确性收益可能比延迟差异更重要；相应 JPEG 像素转换仍须一并适配。

本轮只增加隔离测试与本报告，没有将 goavc 接入桌面应用的生产 H.264 路径。生产 H.265 仍为之前替换的 gen2brain/h265。

## 环境与同批输入

- Windows amd64，Go 1.27.4，Ryzen 7 5700X，CGO_ENABLED=0。
- 主矩阵设置 GOMAXPROCS=2、DecoderConfig.Threads=1；使用默认 SIMD 调度。
- 复用前轮 11 种 x264 输入，新增 422 8-bit、422 10-bit、444 10-bit，以及左/顶部裁剪偏移，共 **15 种有效输入**。
- 普通运动测试图每种 12 帧；1080p、4K 为单个关键帧。包含 Baseline/Main/High、CAVLC/CABAC、P/B、多切片、裁剪、full-range 信号、6 种 8/10-bit planar YUV 格式和本批 MBAFF。
- 用同一版本 FFmpeg 生成参考 YUV，逐个样本直接比较可见平面的字节、帧数、尺寸和最大误差；没有用编码器自回环代替外部参考。
- 使用库自带 AnnexBReader/AccessUnitReader，按完整 AU 调用 SendPacket；ReceiveFrame 后立即复制可见数据并 Release，末尾 Flush 排空显示重排序。
- 高位深与色度格式按各样本设置对应 OutputFormat，避免把调用者请求的格式不符算作解码器失败。

## 正确性：15 个关键帧与 13 个短序列全部匹配

| 输入 | 格式 | 首关键帧 | 12 帧短序列 |
| --- | --- | --- | --- |
| Baseline / CAVLC / P | 420 8-bit | 一致 | 一致 |
| Main / CABAC / P | 420 8-bit | 一致 | 一致 |
| High / CABAC / P/B | 420 8-bit | 一致 | 一致 |
| 四切片 | 420 8-bit | 一致 | 一致 |
| 318×178 显示裁剪 | 420 8-bit | 一致 | 一致 |
| full-range 信号 | 420 8-bit | 一致 | 一致 |
| High 10 | 420 10-bit | 一致 | 一致 |
| High 444 | 444 8-bit | 一致 | 一致 |
| 本批 x264 隔行/MBAFF | 420 8-bit | 一致 | 一致 |
| 1920×1080 | 420 8-bit | 一致 | — |
| 3840×2160 | 420 8-bit | 一致 | — |
| High 422 | 422 8-bit | 一致 | 一致 |
| High 422 | 422 10-bit | 一致 | 一致 |
| High 444 | 444 10-bit | 一致 | 一致 |
| crop_left=8、crop_top=4，显示 312×176 | 420 8-bit | 一致 | 一致 |

**通过项最大样本误差全部为 0。** MBAFF 结果是本批生成输入的结果；PAFF 和其他未纳入样本的组合应按库支持矩阵判断。原始 YUV 正确也不替代 JPEG 所需的色彩转换/去隔行显示处理。

## 错误处理：没有复现前几款库的静默错误画面

| 输入 | 实测结果 |
| --- | --- |
| 空输入 | 无输出帧，正常结束 |
| 只有头部，没有 VCL | AUReader 返回 ErrInvalidData |
| 截断 IDR | 报 CABAC 残差/码流不足，归为 ErrInvalidData |
| 缺失 IDR，只剩 P/B | 报 non-IDR picture without reference，归为 ErrInvalidData |
| 四切片 IDR 删除一片 | 单帧与完整序列均明确报 ErrInvalidData，没有将缺片图像输出为成功 |
| 错误后重新发送完整 IDR | 成功恢复，输出与正常参考首帧一致 |

丢切片测试复用了前面触发 oops1/go.264、go-avkit/h264 静默错误画面的同一输入。这里看到的是 CABAC slice termination at mb 59 错误，避免了仅凭“有像素”误算成功。

## 资源与所有权：独立调用方回归通过

在隔离评估程序中增加 8 个测试/子测试，并以 race 模式运行：

- 取到第一帧后不释放，继续解完后续图片，第一帧没有被覆盖。
- Clone 后释放原帧并关闭 decoder，Clone 的像素仍正确。
- 损坏图片失败后没有残留坏输出，新 IDR 可以恢复。
- 分辨率、单帧字节数、NAL 字节数、slice 数、DPB 数量这五类配置上限，都返回 ErrResourceLimit。

公开 API 的 SendPacket/ReceiveFrame 是单实例串行协议；调用方按约定排空并释放帧。原生同步解码没有中途 context 入口，stream 管道在操作边界检查取消。

## 首帧性能：慢于 hi264，但累计分配更低

同一轮重测、每项 5 次中位数、每次新建 decoder。计时包括 AU 适配、解码、可见 YUV 打包，不含文件读入、公共首 AU 提取、JPEG 编码和进程启动。

| CPU 解码库 | 1080p 首帧 | 4K 首帧 |
| --- | --- | --- |
| 生产 hi264 v0.12.2 | 28.7 ms | 116.5 ms |
| **goavc 0d89f0f** | **37.2 ms** | **141.7 ms** |
| goh264 | 11.7 ms | 47.5 ms |
| oops1/go.264 v1.14.0 | 17.5 ms | 68.0 ms |
| go-avkit/h264 v0.10.0 | 16.8 ms | 63.5 ms |
| rcarmo/go-264 | 38.1 ms | 150.1 ms |

goavc 相对当前 hi264 的本批首帧延迟高约 29.7% / 21.7%。不过，1080p / 4K 每次 Go TotalAlloc 分别约 **25.5 / 99.1 MiB**，hi264 为 **52.5 / 207.3 MiB**。这是累计分配量，不是峰值 RSS；包含调用方输出打包。

另外绕过 AUReader，直接送入完整 AU：1080p / 4K 约 40.2 / 151.1 ms，图片仍精确一致。与主矩阵有运行波动，但没有观察到去掉 AU 组装后明显消除延迟差距。

纯标量 `-tags purego` 代表样本也逐像素匹配。默认构建的主矩阵结果不能被解释为每一个热内核都在使用 AVX2；是否使用向量代码由各内核的调度策略决定。

## 优化建议：先看去块滤波，再拆 CABAC/重建链

使用 1080p High IDR、直接 AU 的短 CPU 采样：

- SendPacket 路径累计约占样本的 82%。
- decodeCABACSlice/宏块解码链累计约 50%；这个调用链还包括预测、反变换、重建，不能把 50% 全算作算术熵解码成本。
- deblock/deblockMB/deblockPlane 累计约 **28%**。
- 更细的热点包括 chromaEdge、bSAtBlocks、CABAC residual/Bin/renormalize，以及 residualAddScalar、idct4Generic。

如果优先改善单张缩略图，**建议先优化 deblock 中的边界强度判定与色度滤波**，再针对 CABAC 与仍走标量的变换/重建做定点优化。该采样是 IDR 首帧，不用于解释完整运动 GOP 的性能。

CPU profile 由短 benchmark 生成（decoder 仍单线程，benchmark 运行时 GOMAXPROCS 为默认 16）；它用于热点定位，性能表使用上面固定 GOMAXPROCS=2 的独立进程数据。

## 库内测试和复现

- `go test github.com/cry5tallize/goavc/... -count=1 -timeout=3m -json`：25 个包通过，7,289 个测试/子测试通过，77 个跳过，0 失败。
- 跳过项包括部分 FFmpeg/ffprobe 不支持的扩展工具参考测试、未开启的长编码 Oracle，以及特定环境分支；完整日志保留，不把跳过项算作验证通过。
- 自建真实输入 API/资源测试：8 项测试/子测试通过，0 跳过，race 模式通过。
- `go vet github.com/cry5tallize/goavc/...`：通过。
- 没有执行无限期 fuzz 或完整外部官方标准语料；本报告的像素结论对应上面列出的输入。

所有程序与原始数据位于 `test-output/codec-evaluation`：

| 文件 | 内容 |
| --- | --- |
| goavc-run.mjs | 有效输入、坏输入、预算、同机基线矩阵 |
| goavc-results.json | 主矩阵的原始数值与固定提交 |
| goavc-extra.mjs / goavc-extra-results.json | 直接 AU、默认/标量构建对照 |
| goavc_contract_test.go | 帧持有、Clone、恢复与五类预算复现 |
| goavc-contract-tests.jsonl | 自建回归结果 |
| goavc-tests.jsonl | 完整库内测试、跳过及包结果 |
| goavc-first1080 | CPU profile，可用 go tool pprof -top 打开 |

源码：[固定提交](https://github.com/cry5tallize/goavc/tree/0d89f0fa2bbbddd5eaeb1865a634c4dcb24a06c4)、[decoder](https://github.com/cry5tallize/goavc/blob/0d89f0fa2bbbddd5eaeb1865a634c4dcb24a06c4/decoder/decoder.go)、[MIT 许可](https://github.com/cry5tallize/goavc/blob/0d89f0fa2bbbddd5eaeb1865a634c4dcb24a06c4/LICENSE)。
