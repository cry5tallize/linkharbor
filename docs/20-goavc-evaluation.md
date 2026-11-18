# goavc CPU 解码评估与版本复测

## v1.0.4：单线程复测与并发解码

复测日期：2026-11-18。使用 [正式 Release `v1.0.4`](https://github.com/cry5tallize/goavc/releases/tag/v1.0.4)，在独立空模块缓存中以 `GOPROXY=direct` 重新获取，确认源码提交为 `bc5a5a80d81c6edcfe79f6cf7c27cd086e31c753`，模块校验和为 `h1:niJ7QUfIHvYSz62zYM23M2LE6D0tdhrwyKEJU5ZlgZQ=`，与评估二进制一致。

应用依赖已升级至 `v1.0.4`。缩略图生成并发限制和 decoder 的 `Threads=1` 均保持不变，未启用下文评估的并行路径；H.265、FFmpeg 兜底和缓存逻辑也未改动。应用 `go test -p 1 ./... -count=1`、`go vet ./...` 和 Windows amd64 无 CGo production 验证构建通过，构建产物的模块信息确认为正式 `v1.0.4`。

### 原口径：单线程同轮对比

沿用 Windows amd64、Ryzen 7 5700X、Go 1.27.4、`CGO_ENABLED=0`、`GOMAXPROCS=2`、`Threads=1`，复用同一适配器、FFmpeg 参考和输入。保留 v1.0.3 二进制，每项 5 轮独立进程交替顺序，取中位数；计入 AU 适配、解码、可见 YUV 打包，不计读盘、公共首 AU 提取、进程启动及 JPEG。

| 输入 | v1.0.3 | v1.0.4 | 耗时变化 |
| --- | ---: | ---: | ---: |
| 1080p 首帧 | 30.94 ms | 30.36 ms | -1.9% |
| 4K 首帧 | 107.07 ms | 99.46 ms | -7.1% |

1080p 的差异小于本轮样本波动，不视为稳定提速；4K 在 5 对中有 4 对更快。累计分配仍约 **26.93 / 104.71 MiB**（1080p / 4K；TotalAlloc，不是峰值）。同轮进程内 5 次中位数的 1080p/4K 基线分别为 hi264 43.33/155.01 ms、goh264 14.85/49.87 ms、oops1/go.264 22.12/72.29 ms、go-avkit/h264 18.20/68.80 ms；未用这些非配对基线计算版本提速。

- 首帧 **15/15**、短序列 **13/13**、直接 AU / `purego` **10/10** 与 FFmpeg 参考字节一致，最大样本误差 0。
- 空输入正常结束且无帧；无 VCL、截断、缺失 IDR、丢切片继续拒绝；像素预算仍返回资源上限错误。
- 全库 **7,940 个测试/子测试通过，79 个跳过，0 失败**；25 个包通过，另 11 个包无测试。调用方所有权、恢复、预算 **8 项 race 回归**通过；库内 `ParallelSlice` **29 个测试/子测试在 race 下通过**，包括六种像素格式和串行回退。
- 默认、`purego` 及并发评估程序 Windows amd64 无 CGo 构建通过，`go vet` 通过。

### 单实例：整宏块行 slice 并行

v1.0.4 的 `DecoderConfig.Threads` 限制单张图内的 slice 并行度：`1` 强制串行，`0` 为自动。有效并行度受 slice 数、`GOMAXPROCS` 和库内上限约束；单 slice、行内切分、MBAFF 等不满足条件的输入仍串行。**同一个 decoder 的公开 API 仍不支持并发调用**。

并发评估单独使用 **`GOMAXPROCS=8`**（本机 8 物理核 / 16 逻辑线程），固定 Go 内存软限制 768 MiB。FFmpeg 8.0 / libx264 生成 `testsrc2` 逐行 4:2:0 输入：1080p 为 24 FPS、96 帧、GOP=48、B=3；4K 为单 IDR。用 `trace_headers` 逐帧确认 slice 数及整宏块行起点。每个配置 5 次独立进程、轮换顺序取中位数；每任务新建 decoder，计入 AU 适配、解码、帧校验与释放，**不计 YUV 拷贝/打包、哈希、I/O 或 JPEG**，所以绝对耗时不与上面的旧矩阵横比。另行在每个配置下用 FFmpeg `framehash` 的 SHA-256 对照所有输出帧：**41 组配置、1,970 帧**全部匹配；计时独立保留 205 条记录。

| 1080p 连续解码（FPS） | `Threads=1` | `2` | `4` | `8` | `0`（自动） |
| --- | ---: | ---: | ---: | ---: | ---: |
| High，1 slice | 54.78 | 53.94 | 55.75 | 55.74 | 54.79 |
| High，4 slices | 54.74 | 76.82 | **87.56** | 86.44 | 86.94 |
| High，8 slices | 54.34 | 80.11 | 88.62 | **95.98** | 95.33 |
| High10，4 slices | 46.28 | 61.75 | **65.08** | 66.53 | 67.99 |

在同一码流上，High 4-slice 从 1 到 4 线程为 **1.60×**，High 8-slice 从 1 到 8 线程为 **1.77×**，High10 4-slice 从 1 到 4 线程为 **1.41×**。4-slice 时设为 8 或自动也最多用 4 个 slice worker，表中的小差异不代表额外线程提速。

| 独立 IDR 延迟（ms） | `Threads=1` | `2` | `4` | `8` | `0`（自动） |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1080p High，4 slices | 23.35 | 15.92 | **11.88** | 11.44 | 11.61 |
| 4K High，8 slices | 83.64 | 55.08 | 44.52 | **39.23** | 38.91 |

IDR 每进程依次解 8 次，表值为各进程任务中位延迟再取中位数。相对 `Threads=1`，4-slice 1080p 设 4 线程耗时下降约 **49%**，8-slice 4K 设 8 线程下降约 **53%**。这不适用于单 slice 首帧。

### 多实例：批量缩略图的吞吐与延迟

同一进程内以 1～8 个 worker 分摊 32 个独立 1080p IDR 解码任务，每任务新建实例；各实例只由自己的 worker 串行驱动。总吞吐为任务数除以整批墙钟时间，任务延迟从实际开始解码算起，**不含排队**；表值为 5 次进程各自统计量的中位数。

| 1-slice 输入，各实例 `Threads=1` | 总吞吐（任务/s） | 任务 p50（ms） | 任务 p95（ms） |
| --- | ---: | ---: | ---: |
| 1 个 worker | 41.36 | 23.94 | 27.79 |
| 2 个 worker | 79.70 | 24.51 | 30.86 |
| 4 个 worker | 151.29 | 26.23 | 29.97 |
| 8 个 worker | **229.72** | 33.35 | 40.44 |

| 4-slice 输入，worker × `Threads` | 总吞吐（任务/s） | 任务 p50（ms） | 任务 p95（ms） |
| --- | ---: | ---: | ---: |
| 1 × 1 | 42.05 | 22.32 | 27.88 |
| 1 × 2 | 63.00 | 16.62 | 20.29 |
| 1 × 4 | 82.72 | **11.16** | **16.66** |
| 2 × 4 | 143.45 | 13.74 | 17.11 |
| 4 × 2 | 202.22 | 19.50 | 22.61 |
| 8 × 1 | **227.92** | 33.08 | 40.21 |
| 8 × 自动 | 223.10 | 33.10 | 46.00 |

本批单 slice 靠 8 个独立实例达到约 **5.55×** 总吞吐，但单任务中位延迟从 23.94 增到 33.35 ms。对 4-slice 样本，**1 × 4** 更适合单张低延迟，**8 × 1** 批量吞吐最高，**4 × 2** 是更低尾延迟的折中。8 个实例全开自动没有提高吞吐，p95 更高；应用若接入，应限制外层并发和每实例线程数，而不是两个层面一起放开。多实例并行不是 v1.0.4 新增能力，本轮未对其单独做跨版本配对，也未测生产并发、峰值内存、实际素材的 slice 分布或长稳。另对 **4 × 2、8 × 自动** 做了带 `-race` 的多实例像素校验，两项均通过。

### 原始记录与复现

本地目录 `test-output/codec-evaluation`（受 `.gitignore` 排除）：

- `goavc-v1.0.4-results.json` / `goavc-v104-extra-results.json`：原矩阵 / 直接 AU 与标量对照。
- `goavc-v104-concurrency-results.json`：slice 起点、41 组像素校验及 205 条计时记录；夹具和哈希为 `samples/v104-concurrency-*`。
- `goavc-v104-tests.jsonl`、`goavc-v104-contract-tests.jsonl`、`goavc-v104-parallel-race-tests.jsonl`、`goavc-v104-concurrency-race-results.json`：库内、调用契约与并发 race 回归。

在隔离评估模块目录构建（保留 `evaluator-goavc-v103.exe`）：

```powershell
go get github.com/cry5tallize/goavc@v1.0.4
$env:CGO_ENABLED='0'
go build -o evaluator-goavc-v104.exe .
go build -tags purego -o evaluator-goavc-v104-scalar.exe .
go build -o evaluator-goavc-v104-concurrency.exe ./cmd/goavcconcurrency
```

从仓库根目录依次执行；不要与其它测试并行计时。夹具已生成时可省略 `--prepare`：

```powershell
node test-output/codec-evaluation/goavc-compare.mjs v1.0.4 evaluator-goavc-v104.exe bc5a5a80d81c6edcfe79f6cf7c27cd086e31c753 evaluator-goavc-v103.exe v1.0.3-9f493b3
node test-output/codec-evaluation/goavc-extra.mjs v104
node test-output/codec-evaluation/goavc-concurrency.mjs --prepare
```

## v1.0.3：首帧耗时再降约 7%～8%，已更新应用

复测日期：2026-11-17。正式模块版本 **`github.com/cry5tallize/goavc v1.0.3`**，注释标签解引用后的源码提交为 **9f493b3e318b4f9a38d991aa703b265b69db6dfa**；`931afbbc914fb0bc668fd5ef0f03117295438223` 是标签对象，不是源码提交。默认和 `purego` 评估二进制均以 `CGO_ENABLED=0` 构建，模块信息确认为 `v1.0.3`。

GitHub [正式 Release](https://github.com/cry5tallize/goavc/releases/tag/v1.0.3) 发布于 **2026-11-17 10:42:04（UTC+8）**。发布后已于 10:44 再次核验：使用独立空模块缓存、`GOPROXY=direct` 从 GitHub 重新获取 `@v1.0.3`，源码提交与上面一致，模块校验和仍为 `h1:ZAofR/e+pscF7I6Ee//nBqS4n9Ux6JznqL6A2vA3Uho=`，默认/标量二进制嵌入的依赖版本及校验和均匹配。此前测试已经使用该标签的同一份源码；创建 Release 未改变标签或模块内容，因此以下数据仍对应正式 `v1.0.3`，没有改用 `@latest`、伪版本或其他提交。

**本批首帧性能继续改善，像素、损坏输入拒绝和资源约束未见回退。** 隔离复测通过并核对正式 Release 后，按要求将应用根目录 `go.mod`、`go.sum` 升级到 `v1.0.3`。H.265、fallback、JPEG 和缓存逻辑保持不变，继续沿用 `video-cover-v5`。

### 与 v1.0.2 的同轮交替对比

沿用既有 `goavc-compare.mjs`、适配器和样本。Windows amd64、Ryzen 7 5700X、Go 1.27.4、GOAMD64=v1、CGO_ENABLED=0、GOMAXPROCS=2、decoder 单线程；保留原 `evaluator-goavc-v102.exe`，每项 5 轮独立进程交替新旧顺序，取中位数。每次新建 decoder，计入 AU 适配、解码和可见 YUV 打包，不计文件读取、公共首 AU 提取、进程启动及 JPEG。性能矩阵先于库内回归执行，没有与本轮后台测试并跑。

| 输入 | v1.0.2（0e29cc3） | v1.0.3（9f493b3） | 耗时下降 |
| --- | --- | --- | --- |
| 1080p 首帧 | 28.66 ms | 26.40 ms | **7.9%** |
| 4K 首帧 | 103.95 ms | 96.54 ms | **7.1%** |

同一组独立进程单次解码的 Go 累计分配中位数：1080p **26.93 → 26.93 MiB**，4K **104.71 → 104.71 MiB**，基本不变。这是 TotalAlloc，包含调用方打包，不是峰值内存；不与单进程内重复 5 次的平均分配混算。

同轮其他库的首帧结果如下，各自为进程内新建 decoder 重复 5 次的中位数，并非与 goavc 配对测量：

| CPU 解码库 | 1080p 首帧 | 4K 首帧 |
| --- | --- | --- |
| hi264 v0.12.2 | 31.89 ms | 121.43 ms |
| goh264 | 11.99 ms | 48.11 ms |
| oops1/go.264 v1.14.0 | 18.72 ms | 70.25 ms |
| go-avkit/h264 v0.10.0 | 19.28 ms | 71.29 ms |

本批 goavc 首帧仍快于 hi264，慢于其余三个候选；其他候选的格式与损坏输入局限仍见前轮报告，不能只按延迟替换。新版改善幅度仅依据上面的同轮 v1.0.2 配对值计算，不使用历史表。小分辨率短序列用于正确性回归，本次未重新测量长视频吞吐，不据此作整体实时性能承诺。

### 正确性、坏输入与调用契约

- 首帧 **15/15**、短序列 **13/13** 的帧数和可见 YUV 字节全部与既有 FFmpeg 参考一致，最大样本误差 **0**。覆盖 420/422/444 的 8/10-bit、CAVLC/CABAC、P/B、多切片、MBAFF、普通裁剪和左/顶部裁剪。
- 空输入正常结束且无帧；无 VCL、截断 IDR、缺失 IDR、丢切片继续明确返回 invalid data，丢切片首帧与完整序列均未被当成成功输出。
- 像素预算继续返回 resource limit exceeded；独立调用方测试覆盖分辨率、单帧字节、NAL 字节、slice 数和 DPB 数量五类预算。
- 直接 AU 和 `purego` 标量对照 **10/10** 逐字节匹配参考，最大误差 **0**；包括 10-bit、444、1080p/4K，标量路径另覆盖 12 帧 High P/B 序列。
- 帧持有、Clone、损坏后新 IDR 恢复和五类预算：**8 个测试/子测试通过，0 跳过、0 失败，race 模式通过**。
- 完整库内测试：**7,871 个测试/子测试通过，78 个跳过，0 失败**；25 个包通过，另 11 个包无测试。跳过项不计入通过。
- `go vet github.com/cry5tallize/goavc/...` 通过；默认与标量 Windows amd64 无 CGo 构建通过。
- 应用 `go test -p 1 ./... -count=1`、`go vet ./...` 全部通过；Windows production 无 CGo 构建成功，产物 `bin/linkharbor.exe` 的模块信息确认为 `goavc v1.0.3`，校验和与正式模块一致。二进制受 `.gitignore` 排除，不纳入 Git 提交。

新版源码包含整边去块滤波 SIMD、预测均值/加权、分数像素运动补偿、IDCT＋重建融合及读位缓存/扫描等优化。本轮验证的是版本整体效果，不把首帧收益归因于单个内核，也不将默认构建解释为全部路径都使用 AVX2。未扩展样本外的 Profile/格式支持声明，未执行无限期 fuzz、完整官方语料或长期稳定性测试。

### 原始记录与复现

本轮文件均在 `test-output/codec-evaluation`，保留历史二进制和历史 JSON，不覆盖旧版结果：

| 文件 | 内容 |
| --- | --- |
| `goavc-v1.0.3-results.json` | 63 项主矩阵记录：像素、坏输入、预算、新旧交替计时和同轮其他库基线 |
| `goavc-v103-extra-results.json` | 10 项直接 AU / 标量输出对照 |
| `goavc-v103-tests.jsonl` | 完整库内测试、子测试、跳过和包结果 |
| `goavc-v103-contract-tests.jsonl` | 调用方所有权、恢复和资源预算 race 回归 |
| `goavc-v103-release-verification.json` / `goavc-verify-release.mjs` | Release 发布后重新直连获取、标签解引用、模块校验和及二进制版本核验记录 / 脚本 |
| `evaluator-goavc-v103.exe` / `evaluator-goavc-v103-scalar.exe` | 本轮默认 / 标量评估程序 |

在隔离模块目录执行（`go get` 不在应用根目录执行）：

```powershell
go get github.com/cry5tallize/goavc@v1.0.3
$env:CGO_ENABLED='0'
go build -o evaluator-goavc-v103.exe .
go build -tags purego -o evaluator-goavc-v103-scalar.exe .
$env:GOMAXPROCS='2'
cmd /d /c "go test github.com/cry5tallize/goavc/... -count=1 -timeout=3m -json > goavc-v103-tests.jsonl"
go vet github.com/cry5tallize/goavc/...
$env:CGO_ENABLED='1' # 仅 race 检测需要 C 工具链；评估二进制仍为 CGO=0
cmd /d /c "go test -race -run ^TestGoAVC -count=1 -timeout=3m -json . > goavc-v103-contract-tests.jsonl"
```

JSONL 应保留 Go 输出的原始 UTF-8 字节；本轮用 Node.js `spawnSync` 直接保存 stdout Buffer。上面的 `cmd` 重定向同样避免 Windows PowerShell 文本管道按本机代码页解码，导致中文测试名乱码甚至破坏 JSON；复现时同时检查各命令退出码。

从仓库根目录运行矩阵；性能计时应与上述测试分开执行：

```powershell
node test-output/codec-evaluation/goavc-compare.mjs v1.0.3 evaluator-goavc-v103.exe 9f493b3e318b4f9a38d991aa703b265b69db6dfa evaluator-goavc-v102.exe v1.0.2-0e29cc3
node test-output/codec-evaluation/goavc-extra.mjs v103
```

源码：[v1.0.3 固定提交](https://github.com/cry5tallize/goavc/tree/9f493b3e318b4f9a38d991aa703b265b69db6dfa)。隔离评估模块目录受 `.gitignore` 排除；上述原始文件保存在本地，不随本报告自动进入版本控制。

## v1.0.2：首帧耗时再降 12%～15%，已更新应用

复测日期：2026-11-17。使用正式模块版本 **`github.com/cry5tallize/goavc v1.0.2`**，对应提交 **0e29cc366e659a495de3ec9f0c546ef8f7f87b64**。应用 `go.mod`、`go.sum` 和 `bin/linkharbor.exe` 已更新；H.265 依赖与现有 fallback、指标统计逻辑保持不变。

### 与应用原用 rc1 的同轮对比

Windows amd64、Ryzen 7 5700X、Go 1.27.4、CGO_ENABLED=0、GOMAXPROCS=2、decoder 单线程。保留 rc1 二进制，使用相同适配器和输入，每项 5 轮独立进程交替先后顺序，取中位数。每次新建 decoder，计入 AU 适配、解码和可见 YUV 打包，不计文件读取、进程启动和 JPEG。

| 输入 | rc1（6af0bec） | v1.0.2（0e29cc3） | 耗时下降 |
| --- | --- | --- | --- |
| 1080p 首帧 | 32.51 ms | 27.66 ms | **14.9%** |
| 4K 首帧 | 126.54 ms | 111.19 ms | **12.1%** |

同一组独立进程单次解码的 Go 累计分配：1080p **27.93 → 26.93 MiB**，4K **108.64 → 104.71 MiB**；这是 TotalAlloc，不是峰值内存。

同轮 hi264 的 1080p/4K 首帧为 30.27/116.90 ms，goh264 为 11.97/46.03 ms（各自进程内 5 次中位数）。本批首帧 goavc 已略快于 hi264；改善幅度只用上表配对的 rc1 基线计算。结果适用于本批 CPU 首帧输入，完整视频吞吐需按对应工作负载测量。

### 正确性、资源约束与应用回归

- 首帧 **15/15**、短序列 **13/13** 与 FFmpeg 逐像素一致，最大样本误差 **0**。覆盖 420/422/444 的 8/10-bit、CAVLC/CABAC、P/B、多切片、MBAFF 和左/顶部裁剪。
- 截断、缺失 IDR、丢切片、无 VCL 继续明确报错；空输入无帧；像素预算返回 ErrResourceLimit。
- 直接 AU 和 `purego` 标量构建共 **10/10** 项匹配参考，包含 10-bit、444、1080p/4K 与 12 帧 P/B 序列。
- 完整库测试：**7,315 个测试/子测试通过，78 个跳过，0 失败**；25 个包通过，另 11 个包无测试。跳过项不计入通过。
- 调用方帧持有、Clone、损坏后恢复和五类资源预算：**8 项 race 回归通过**。
- 应用 `go test -p 1 ./... -count=1`、`go vet ./...` 通过；Windows production 构建成功，二进制模块信息确认为 `goavc v1.0.2`。

新版变更集中于运动补偿任务合并、B 预测快路、零/DC 残差、CABAC 位读取及网格访问。当前应用仍只放行 8-bit YUV420 独立同步样本，未因库的格式覆盖扩大 JPEG 路径；输出回归一致，本次沿用 `video-cover-v5` 缓存。

### 原始记录与复现

原始数据位于 `test-output/codec-evaluation`：

- `goavc-v1.0.2-results.json`：正确性、损坏输入、预算、配对计时与同轮基线。
- `goavc-v102-extra-results.json`：直接 AU 和标量输出对照。
- `goavc-v102-tests.jsonl`、`goavc-v102-contract-tests.jsonl`：库内及调用方回归。

在隔离评估模块升级至 `v1.0.2` 后构建 `evaluator-goavc-v102.exe`，保留原 `evaluator-goavc-rc1.exe`，从仓库根目录运行：

```powershell
node test-output/codec-evaluation/goavc-compare.mjs v1.0.2 evaluator-goavc-v102.exe 0e29cc366e659a495de3ec9f0c546ef8f7f87b64 evaluator-goavc-rc1.exe rc1-6af0bec
```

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
