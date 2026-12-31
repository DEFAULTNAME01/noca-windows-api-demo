# NOCA Windows API Demo

Native Windows x64 build demo for NVIDIA NOCA v0.0.2. It packs Responses
requests and extracts text from Responses JSON or a subset of SSE over
stdin/stdout. The demo runs offline and exposes only the API examples, version,
and help.

NOCA-Windows 是基于 [NVIDIA/NOCA 的 Go CLI](https://github.com/NVIDIA/NOCA/tree/0807956d52a0da2664259973ceb5d1e9122dd00f) 的社区适配示例。它补齐 Windows x64 编译依赖，并提供两个本地命令，分别用于封装 Responses 请求和解析返回文本。

**源码直接引用上游。** 仓库只保存新增代码、测试、构建脚本和版本信息。程序通过标准输入和标准输出传递 JSON。HTTP 传输、服务地址、鉴权、重试均由调用方处理。示例不启动模型、浏览器、沙箱、网关或完整 Agent。

## 在 Windows 上构建

需要 Windows x64、PowerShell 7.2 或更高版本、[Go 1.26.12 或更高版本](https://github.com/NVIDIA/NOCA/blob/v0.0.2/go.mod)。本例用 Go 1.27.5 测试。无需管理员权限、C 编译器、WSL、Docker 或 Python。建议解压到较短路径。

克隆此仓库或解压 GitHub Release 的源码包，进入源码目录，在 PowerShell 7 中运行以下命令。

```powershell
pwsh -NoProfile -File .\Build.ps1
.\dist\noca-api-demo.exe version
.\dist\noca-api-demo.exe api --help
```

第一次构建会从 GitHub 下载固定提交的源码 ZIP，Go 按上游 `go.mod` 和 `go.sum` 获取依赖。脚本使用 `-mod=readonly`，不修改依赖声明。测试通过后生成 `dist\noca-api-demo.exe`，再次构建会更新这个示例文件。运行示例无需联网。

如果已缓存 Go 模块，可以用[官方提交 ZIP](https://codeload.github.com/NVIDIA/NOCA/zip/0807956d52a0da2664259973ceb5d1e9122dd00f) 离线构建。请下载提交链接对应的 ZIP，标签 ZIP 的目录名和哈希不同。

```powershell
$env:GOPROXY = 'off'
.\Build.ps1 -SourceZip .\NOCA-0807956d52a0da2664259973ceb5d1e9122dd00f.zip
```

如 Go 未加入 PATH，可附加 `-GoExe 'C:\Go\bin\go.exe'`。如 SHA-256 校验失败，先核对版本、下载来源及文件完整性。构建缓存位于 `.build/`，可在构建完成后清理。

## API 数据格式

```powershell
$demo = '.\dist\noca-api-demo.exe'
'{"model":"demo-model","text":"hello","stream":false}' | & $demo api pack
# {"input":"hello","model":"demo-model","store":false,"stream":false}

'{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}' | & $demo api unpack
# {"text":"ok"}

.\Test-Example.ps1
```

| 命令 | 输入与约束 | 输出 |
| --- | --- | --- |
| `api pack` | 必填 `model`、`text`，可选布尔 `stream` 和内联 `image`。拒绝未声明字段和重复键 | 文本放入 `input`。有图时组合 `input_text` 与 `input_image.image_url`。固定 `store=false` |
| `api unpack` | Responses JSON 或逐行的文本 SSE 子集。流式输入需要 `response.completed`，仅有 `[DONE]` 会报错 | 输出 `{"text":"…"}`。拒绝错误、未完成流及空文本 |

图片字段接受 PNG、JPEG 或 WebP 的 Base64 data URI。仅检查声明的类型、编码及长度，未解码像素。输入上限为请求 12 MiB、文字 64 KiB、图片字节 8 MiB、响应 4 MiB、提取文本 1 MiB。每条 SSE 的 `data:` 需独占一行，不支持工具事件和任意多行 SSE。错误返回非零退出码。完整图文示例及 SSE 输入见 [Test-Example.ps1](Test-Example.ps1)。

## Windows 适配位置

| 文件 | 用途 |
| --- | --- |
| [upstream.json](upstream.json) | 固定 [v0.0.2](https://github.com/NVIDIA/NOCA/releases/tag/v0.0.2) 的提交 `0807956d52a0da2664259973ceb5d1e9122dd00f` 和 ZIP SHA-256 |
| [Build.ps1](Build.ps1) | 只提取构建需要的上游目录。用 Go `-overlay` 在临时目录替换 `cmd/root.go` 的入口和配置加载位置，保留原始文件。设定 `GOOS=windows`、`GOARCH=amd64`、`CGO_ENABLED=0` |
| [process_windows.go](overlay/internal/router/process_windows.go) | 上游仅有 [Unix 进程属性实现](https://github.com/NVIDIA/NOCA/blob/v0.0.2/internal/router/process_unix.go)。补充 Windows 的 `routerProcessAttributes`，复用现有 `x/sys/windows`，本示例不会启动该进程 |
| [demo_windows.go](overlay/cmd/demo_windows.go) | 保留上游 `version`，仅开放帮助与 API 数据转换，禁用配置加载和双击提示 |
| [api_windows.go](overlay/cmd/api_windows.go) | 使用已有 Cobra 和 Go 标准库校验、序列化及解析数据 |

构建只运行本示例新增的 Go 测试和命令行测试，未运行上游整套集成测试。`.build/`、`dist/`、本机配置及凭据不应提交。若切换上游版本，先复核入口、Windows 支持和模块依赖，再更新固定提交及校验值。

[Windows CI](https://github.com/DEFAULTNAME01/noca-windows-api-demo/actions/workflows/windows.yml) 使用 GitHub 托管的 Windows x64 runner、Go 1.27.5 和空的 Go 模块及构建缓存运行同一构建脚本。

## 许可与来源

本仓库原创的适配代码、脚本、测试及文档采用 [MIT + No Capture 1.1](LICENSE)（`LicenseRef-MITNC-1.1`），独立维护，未获 NVIDIA 官方背书。NVIDIA/NOCA 仍按上游 [Apache-2.0](https://github.com/NVIDIA/NOCA/blob/v0.0.2/LICENSE) 许可分发。上游 [NOTICE](https://github.com/NVIDIA/NOCA/blob/v0.0.2/NOTICE) 和[第三方声明](https://github.com/NVIDIA/NOCA/blob/v0.0.2/THIRD_PARTY_NOTICES.md) 保留在原仓库。此源码包不包含上游代码、依赖副本或编译产物。
