# OFD / PDF 转换器 [![Go Reference](https://pkg.go.dev/badge/github.com/zc310/ofd-pdf-converter.svg)](https://pkg.go.dev/github.com/zc310/ofd-pdf-converter)

使用 Go 和 [gowt](https://github.com/haiodo/gowt) 构建的中文原生桌面小工具，
通过 [zc310/ofd](https://github.com/zc310/ofd) 的公开接口实现 OFD 与 PDF 双向转换。
文件在本机处理，无需上传，也无需安装 Office、Chrome 或 WebView。

## 使用

1. 点击“添加文件”选择 OFD、PDF，或点击“添加目录”登记一个目录；
   也可将文件和目录一起拖入列表。
2. 目录在列表中只占一行，不提前展开文件。重复来源会忽略，添加上级目录会替换已登记的下级来源。
3. 输出目录留空时，每份结果放在对应输入目录下的 `转换结果` 子目录；
   也可以选择或输入统一输出目录。
4. 点击“开始转换”。目录边递归检索边转换，匹配扩展名大小写混合的 OFD/PDF；
   一个文件失败后继续处理其余文件。
5. 选中任务查看完整输入/输出路径、错误和诊断；成功后可打开输出目录。

添加目录只检查所选路径，开始时才读取目录内容，因此开始前新增的文件也会被发现。
检索和转换都在后台串行进行，界面显示当前文件、成功、完成但有提示及失败的累计数量，
不提前计算总文件数或显示百分比。目录每次分批读取 128 个条目，不建立完整文件队列，
内存仍受目录深度和当前单份文档大小影响。
无法访问的路径计入失败，其他可访问目录继续处理；不相关格式自动忽略。
请避免在转换过程中移动或新增源文件，以免目录内容变化影响处理范围。

检索时跳过名为 `转换结果` 的子目录，以及当前选定的统一输出子目录，避免重新加入转换产物。
如果直接选择默认的 `转换结果` 目录，仍可处理其中的文件。递归过程中不跟随符号链接；
用户直接选择的文件或目录链接会先解析后去重。
默认输出仍分别放在每个源文件旁的 `转换结果` 中；指定统一输出目录时，
保留相对于所选根目录的子目录结构。例如选择 `资料/`，`资料/合同/甲.pdf`
会保存为 `输出目录/合同/甲.ofd`，需要的目录会自动创建。
单独添加的文件直接输出到统一输出目录；被所选目录包含的单文件来源会由目录统一处理。
结果路径仍然重名时通过自动编号区分，不覆盖已有文件。
流式目录转换的统一输出目录不能等于任一源目录或位于其上级，避免生成的文件被再次扫描；
可以选择源目录以外的位置，或其内部独立的输出子目录。

主要操作按钮提供图标和中文标签，图标跟随系统明暗主题。
右上角“关于”使用带标题栏的独立窗口，切换焦点后仍保持显示，可按 Esc 或点击“关闭”退出。
其中可查看项目介绍、技术来源和开源许可证，并点击项目地址在默认浏览器中打开：
[github.com/zc310/ofd-pdf-converter](https://github.com/zc310/ofd-pdf-converter)。

已有文件不会覆盖，重名自动使用 `文件名 (1).pdf` 等名称。转换先写临时文件，
成功并关闭后保存。支持硬链接的文件系统会一次性发布完整结果；
其他文件系统回退为独占创建后复制，复制期间可能看到正在保存的文件。
正常失败或取消会清理本次未完成的输出；强制结束进程或断电可能留下临时文件，
或在复制保存阶段留下不完整输出。

“取消”会停止当前转换并取消尚未开始的任务，已完成结果保留。
关闭窗口时会先取消任务并等待清理结束；引擎在取消检查点响应，可能需要等待。
再次点击“开始转换”会重试失败或取消的来源，已经成功的来源不重复处理。
目录重试会重新检索并处理整个目录，可能为之前成功的文件生成编号结果，不提供断点续传。
转换期间不可修改来源列表、输出目录和高级设置。

“高级设置”提供：

- **PDF 打开密码**：在列表中仅选中一份 PDF，再为该文件填写密码；只保存在运行内存中，
  不写入配置或日志，成功后清空。目录内的加密 PDF 会报告失败，可将其单独添加后处理；
  添加前先移除覆盖它的目录来源。不提供 PDF 密码破解或权限绕过。
- **OFD → PDF 有损压缩图片**：默认关闭，启用后可能降低画质，且不保证文件一定更小。

运行时使用动画进度条，完成后显示汇总；不代表当前文件的页面进度。
每个目录最多保留 100 条错误和诊断详情，超出时保留总数，不累积完整逐文件结果列表。

## 转换范围

不保证完全无损，也不保留原数字签名的有效性。字体替代、复杂透明效果、颜色、
表单和交互内容可能变化。PDF 导入遇到已报告的近似或缺失时，状态显示“完成但有提示”；
详情最多展开 100 条诊断，并显示未展开的条数。没有诊断也不代表所有内容都已完整保留。

详细范围见引擎的 [PDF 支持清单](https://github.com/zc310/ofd/blob/v0.2.3/docs/PDF-SUPPORT.md)。

## 运行与构建

工具链要求见 [go.mod](go.mod)（Go 1.27.2 或更新版本）。固定使用发布依赖，
不需要相邻的 OFD 源码仓库，也不需要 C 编译器：

```sh
go run .
```

可在启动时传入文件或目录路径，如 `go run . example.ofd example.pdf documents/`。
编译示例（以下交叉编译命令使用 POSIX shell）：

```sh
mkdir -p /tmp/ofd/ofd-pdf-converter
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
  -o /tmp/ofd/ofd-pdf-converter/converter .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" \
  -o /tmp/ofd/ofd-pdf-converter/converter-macos .
```

Windows 发行包使用固定的
[go-legacy-win7 v1.27.4-1](https://github.com/thongtech/go-legacy-win7/releases/tag/v1.27.4-1)
编译，以引入面向 Windows 7/8/8.1 及早期 Windows 10 的运行时兼容补丁。
Linux、macOS 和 Linux 测试仍使用官方 Go；模块的最低工具链要求不变。
本地可在 Linux amd64 主机上安装到独立目录并构建 Windows 包（安装脚本需 Python 3.12+）：

```sh
python3 scripts/install_legacy_go.py \
  --destination /tmp/ofd/ofd-pdf-converter/go-legacy-win7
python3 scripts/release.py --os windows --arch amd64 --version v0.1.0 \
  --go /tmp/ofd/ofd-pdf-converter/go-legacy-win7/bin/go \
  --output /tmp/ofd/ofd-pdf-converter/release
```

将 `--arch amd64` 改为 `--arch arm64` 可构建 Windows ARM64 包。
安装脚本按发布页的固定 SHA-256 验证归档，不替换系统 Go；打包脚本使用明确选择的
`go` 路径并设置 `GOTOOLCHAIN=local`，防止自动切换回官方编译器。
包内 `TOOLCHAIN.json` 和 `BUILD-INFO.txt` 记录工具链来源、版本及归档校验值，
`SOURCES.md` 提供对应源码和补丁地址。

运行环境：

| 平台 | 运行条件 |
|------|----------|
| Linux | glibc、GTK 3 及 X11/Wayland 桌面；打开目录需要 `xdg-open`。Alpine/musl 不支持。 |
| Windows | 使用 go-legacy-win7 兼容工具链编译；gowt 自身仍声明 Windows 10+，完整程序在 Windows 7/8/8.1 的 GUI、字体、文件对话框等尚未验证，不能据此承诺支持。ARM64 仍面向 Windows on ARM，不适用于 Windows 7。 |
| macOS | gowt 要求 macOS 13 或更新版本；本项目仍需在真实 macOS 桌面验证，尚未制作 `.app` 或签名公证。 |

Debian/Ubuntu 可安装 `libgtk-3-0`（部分版本为 `libgtk-3-0t64`），
精简环境另需 `librsvg2-common` 和中文字体（例如 `fonts-noto-cjk`）。
交叉编译成功不代表已验证对应平台的界面、拖放和文件管理器行为。

## CI 与自动发布

[GitHub Actions](https://github.com/zc310/ofd-pdf-converter/actions) 在分支推送、Pull Request
及 tag 推送时运行 Go 测试、竞态检查、`go vet` 和 Linux Xvfb 界面测试；
全部通过后构建 Linux、Windows、macOS 的 amd64、arm64 共 6 个发行包。
分支和 PR 的构建包保存在 Actions artifacts 中，默认保留 7 天。
Windows 两种架构均使用上述固定兼容工具链；其他平台使用 `setup-go` 安装的官方 Go。

推送新 tag 会在全部平台打包成功后自动创建
[GitHub Release](https://github.com/zc310/ofd-pdf-converter/releases)，上传 6 个压缩包和
`SHA256SUMS.txt`，例如：

```sh
git tag v0.1.0
git push origin v0.1.0
```

任意 tag 均触发发布；含 `-` 的 tag（例如 `v0.2.0-beta.1`）标记为预发布。
流程使用仓库自带的 `GITHUB_TOKEN`，无需额外配置发布密钥。
同名 Release 已存在时会停止，避免覆盖已发布的文件；手动运行 workflow 只构建，不发布。

| 平台 | 架构 | 发行包 |
|------|------|--------|
| Linux | amd64、arm64 | `.tar.gz`，需 GTK 3 和 glibc |
| Windows | amd64、arm64 | `.zip`，内含不弹控制台的 `.exe` |
| macOS（文件名为 darwin） | amd64、arm64 | `.tar.gz`，内含命令行可启动的 GUI 可执行文件 |

压缩包包含程序、README、LICENSE、NOTICE、构建及工具链信息、依赖版本及许可文本；
`SOURCES.md` 提供依赖源码地址，`SOURCES/` 附带 gowt、textprocessing 和 scanx 的原始模块源码。
scanx 当前版本缺少文件头引用的 LICENSE，包内保留原声明并附上所引用的 FreeType 许可全文，
来源在 `SOURCES.md` 中说明。
Windows 程序未做代码签名，macOS 暂未制作 `.app`、Developer ID 签名或公证。
CI 在 Linux 上交叉编译全部目标，不代表已验证各系统和架构的桌面运行。

本地打包使用相同脚本（Python 3.11 或更新版本），例如：

```sh
python3 scripts/release.py --os linux --arch arm64 --version v0.1.0 \
  --output /tmp/ofd/ofd-pdf-converter/release
```

## 验证

普通测试使用内存生成的文档和临时目录，不依赖网络或本机样本文件：

```sh
go test ./...
go test -race ./...
go vet ./...
git diff --check
```

界面测试通过 gowt 的 QA 驱动执行真实窗口操作，默认跳过。
Linux 无桌面时可使用 GTK 3 和 Xvfb：

```sh
mkdir -p /tmp/ofd/ofd-pdf-converter/preview /tmp/ofd/ofd-pdf-converter/tmp
go build -tags gowtqa -o /tmp/ofd/ofd-pdf-converter/converter-qa .
TMPDIR=/tmp/ofd/ofd-pdf-converter/tmp \
  OFD_GUI_TEST=1 OFD_GUI_APP=/tmp/ofd/ofd-pdf-converter/converter-qa \
  GOWT_QA_ARTIFACTS=/tmp/ofd/ofd-pdf-converter/preview \
  xvfb-run -a go test -run TestGUI -count=1 -v .
```

QA 构建仅用于测试；正常构建不包含 QA 服务。自动界面测试不能替代真实桌面的拖放、
多屏 DPI、系统关闭和文件管理器验证。

Linux 还可在上述测试命令中增加 `GDK_BACKEND=x11 OFD_NATIVE_X11_TEST=1`，
通过原生鼠标事件验证“关于”按钮及窗口失焦后的可见性。该测试另需 Python 3、
`libX11` 和 `libXtst`，仅应在独立的 Xvfb 测试显示中启用，以免移动实际桌面的鼠标。

## 许可

本项目采用 [Apache-2.0](LICENSE)。主要直接依赖为 gowt（EPL-2.0）
和 zc310/ofd（Apache-2.0），归属说明见 [NOTICE](NOTICE)。
发行脚本按目标平台收集实际引用模块及其许可证、NOTICE、内置资源归属和源码获取信息；
依赖变更后应重新核对归属与发行包内容。
