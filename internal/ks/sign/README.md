# 快手签名（sig4）

`github.com/cry5tallize/xhs_spider_desktop/internal/ks/sign` 是纯 Go 的 `__NS_hxfalcon` 实现。没有 JavaScript 运行时，没有 cgo，不启动子进程，也不读取浏览器配置。

浏览器在 `www.kuaishou.com`、`live.kuaishou.com` 和创作者站上用一套混淆过的引擎生成令牌：

```
HUDR_<设备信息 blob>$HE_<45 字节容器>
```

令牌作为 query 参数 `__NS_hxfalcon` 提交，同行的 `caver=2` 是引擎版本号。

## 组成

| 文件 | 内容 |
| --- | --- |
| `falcon.go` | 签名器、`BuildInput`、序列化与容器组装 |
| `keystream.go` | 自定义 BLAKE2s、三路 LFSR、非标准 ChaCha20、TLV 与 base64 原语 |
| `jsvalue.go` | JS 值语义：`Number::toString`、`JSON.stringify` 键序、UTF-16 排序 |
| `endpoints.go` | 直播站 `/live_api/* → /rest/k/*` 映射、www 白名单 |

## 用法

```go
signer := sign.NewFalconSigner(sign.WithSDKVersion(sign.SDKVersionLive))

token, err := signer.Sign(sign.Params{
    Path:        sign.LiveSignPath("/live_api/liveroom/websocketinfo"),
    Method:      http.MethodGet,
    Query:       sign.NewObject("liveStreamId", id),
    ContentType: "application/json",
})
```

`kuaishou.Client` 已经这么做了；直接使用客户端时不需要关心这一层。

## 三个必须理解的约束

**1. 签名器是有状态的。** 令牌里带引擎创建时间、调用计数和 `KsGuard` 计数，三者逐次变化。所以一个签名器对应一个「浏览器页面会话」，进程内复用，不要每次请求新建。`Sign` 带互斥锁，可并发调用。

**2. JS 对象键序进签名。** `JSON.stringify` 按「整数下标键升序在前、其余按插入顺序」遍历，body 的键序直接进入被哈希的字节。因此本包用 `Object`（有序键值对切片）而不是 `map`；传 `map[string]any` 会 panic 并说明原因 —— Go 的 map 没有顺序，静默选一个顺序会产出「看起来对但服务端不认」的签名。

**3. JS 的数字与字符串化规则和 Go 不同。** `1.0` 在 JS 是 `"1"`，`1e-7` 是 `"1e-7"`；`Array.prototype.sort` 按 UTF-16 码元比较，星平面字符的次序与码点序相反。这些都在 `jsvalue.go` 里按 ECMAScript 规范实现，并有测试锁定。

## 两个站点参数不同

| | www / cp | 直播站 |
| --- | --- | --- |
| `SDKVersion` | `43468` | `43469` |
| 空 body 的 `form` / `requestBody` | **省略**（`OmitEmptyBody`） | **保留为空对象** |

写错任一项都会被服务端拒绝，而错误码不会告诉你原因。

## 直播站的路径映射

浏览器签名算的是网关路径 `/rest/k/*`，实际请求的却是 `/live_api/*`。把签名算在可见路径上会得到一个语法合法但服务端不认的令牌，所以 `LiveSignaturePaths` 是算法的一部分，不是装饰。用法是 `LiveSignPath(path)` 取签名路径，请求仍然发原路径。

## 对拍基准

`testdata/falcon_vectors.json` 有 14 条向量，覆盖直播 / www、空 body、中文、emoji、整数键序、数字格式与 cp `projectInfo`。Go 实现与它们**逐字节一致**。

向量由 `testdata/genvectors.py` 生成，来源是仓库里已有的纯算实现 `utils/sign/falcon_pure.py`（该实现本身已对真实浏览器引擎逐字节校验过）。这个脚本只是开发期工具，**Go 库和测试都不需要 Python**：

```powershell
python sign/testdata/genvectors.py
go test ./sign -count=1
```

## 已知边界

- 只实现 sig4。`__NS_sig3` 是另一套引擎，尚未移植。
- 未实现 webweapon 的 `kwfv1` / `kwscode`：那两个值由官方 Brook 字节码脚本计算，纯 Go 需要先移植虚拟机。
- `DefaultSecsStack` 与 `DefaultScriptsLen` 来自一次真实会话采样。页面结构变化时它们是可配置项（`WithSecsStack`、`WithScriptsLen`）。
