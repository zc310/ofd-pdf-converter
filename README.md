# OFD / PDF 转换器 [![Go Reference](https://pkg.go.dev/badge/github.com/zc310/ofd-pdf-converter.svg)](https://pkg.go.dev/github.com/zc310/ofd-pdf-converter)

<img src="assets/icon.svg" alt="双文档和双向箭头组成的应用图标" width="96">

使用 Go 和 [MyGo](https://github.com/egoist/mygo) 原生 UI 构建的桌面工具，
通过 [zc310/ofd](https://github.com/zc310/ofd) 的公开接口实现 OFD 与 PDF 双向转换。
文件在本机处理，无需上传，也无需安装 Office、Chrome 或 WebView。

界面支持简体中文、繁体中文和英文，启动时根据系统首选语言选择；没有匹配语言时使用简体中文。
系统或转换引擎返回的错误和诊断可能使用其他语言。默认输出目录在中文界面为“转换结果”，
在英文界面为 `Conversion Results`；目录扫描会跳过这两种默认结果目录。

<a href="https://github.com/zc310/ofd-pdf-converter/releases/download/v0.0.3/Screenshot.From.2026-11-30.17-57-59.png">
  <img src="https://github.com/zc310/ofd-pdf-converter/releases/download/v0.0.3/Screenshot.From.2026-11-30.17-57-59.png" alt="OFD / PDF 转换器界面截图，点击查看原图" width="480">
</a>

[下载安装](#下载安装) · [使用说明](#使用说明) · [转换限制](#转换限制) ·
[源码构建](#源码构建) · [打包与发布](#打包与发布) · [开发验证](#开发验证)

## 下载安装

在 [GitHub Releases](https://github.com/zc310/ofd-pdf-converter/releases) 下载对应系统与架构的文件。
普通 Intel/AMD 64 位电脑选择 `amd64`，ARM64 设备选择 `arm64`；
macOS 文件名中的 `darwin` 代表 macOS。发布页同时提供 `SHA256SUMS.txt` 供校验。

| 平台 | 架构 | 安装包 | 便携包 | 运行条件 |
|------|------|--------|--------|----------|
| Linux | amd64、arm64 | `.deb`、`.rpm` | `.tar.gz` | glibc、GTK 3、OpenGL、`zenity`、`xdg-open` |
| Windows | amd64、arm64 | `-setup.exe` | `.zip` | Direct3D 11；ARM64 面向 Windows 10/11 on ARM |
| macOS | amd64、arm64 | `.dmg` | `.tar.gz` | macOS 13+ |

### Linux

Debian/Ubuntu 使用 DEB，Fedora 等 RPM 系统使用 RPM。将下列文件名替换为实际下载的版本；
ARM64 设备将 `amd64` 改为 `arm64`：

```sh
# Debian / Ubuntu
sudo apt install "./ofd-pdf-converter_<版本>_linux_amd64.deb"

# Fedora 等 RPM 系统
sudo dnf install "./ofd-pdf-converter_<版本>_linux_amd64.rpm"
```

包管理器会安装声明的运行依赖，开始菜单提供带图标的入口。
程序安装在 `/opt/ofd-pdf-converter`，`/usr/bin/ofd-pdf-converter` 为启动链接。
推荐安装中文字体，例如 Debian/Ubuntu 的 `fonts-noto-cjk`。
卸载可使用系统包管理器移除 `ofd-pdf-converter`。

使用便携包或从源码运行时，需要自行安装运行依赖。Debian/Ubuntu 示例：

```sh
sudo apt install libgtk-3-0 libgl1 fonts-noto-cjk zenity xdg-utils shared-mime-info
```

### Windows

运行对应架构的 `-setup.exe`，程序会安装到当前用户目录，创建开始菜单、桌面快捷方式和卸载入口，
无需管理员权限，也不会改写 PDF/OFD 的默认打开方式。卸载只清理安装包内的文件，
不会递归删除用户额外保存的文档；也可解压 `.zip` 后直接运行。

amd64 发行包使用兼容工具链，用户反馈 Windows 7、Windows 8、Windows 8.1 可运行。
MyGo 官方运行要求仍为 Windows 10/11，旧系统下的全部功能尚待验证。
Windows 程序及安装程序未做代码签名。

### macOS

打开 DMG，将 `OFD PDF Converter.app` 拖到 `Applications`；卸载时将应用移到废纸篓。
安装包仅做 ad-hoc 签名，未进行 Developer ID 签名或 Apple 公证，系统可能提示无法验证开发者。
确认来源后按系统提示打开，无需修改系统安全设置。真实 macOS 桌面启动仍需验证。

## 使用说明

1. 点击“添加文件”多选 OFD/PDF，或点击“添加目录”；也可以将文件和目录拖入窗口。
2. 选择输出位置。留空时，每份结果保存在源文件所在目录的 `转换结果` 子目录中。
3. 点击“开始转换”。目录会边递归检索边转换，一个文件失败后继续处理其他文件。
4. 选中任务查看完整路径、错误和诊断；成功后可点击“打开输出目录”。
   勾选行首复选框可选择多项，再点击“移除选中”。

主窗口默认 900 × 640，可拖动边框调整大小。目录在列表中只占一行，不提前展开文件。
检索与转换在后台串行进行，界面显示当前文件和成功、完成但有提示、失败的累计数量；
忙碌动画不代表页面进度，也不提前计算总文件数或显示百分比。

### 输出、取消与重试

已有文件不会覆盖，重名自动使用 `文件名 (1).pdf` 等名称。
指定统一输出目录时保留所选目录下的相对路径，例如 `资料/合同/甲.pdf`
会保存为 `输出目录/合同/甲.ofd`；单独添加的文件直接放在统一输出目录中。
统一输出目录不能等于任一源目录或位于其上级，可以位于源目录之外或其内部独立的子目录中。

点击“取消”会停止当前转换和后续任务，已完成结果保留。关闭窗口时会先取消并等待清理结束；
引擎在取消检查点响应，可能需要等待。转换期间不可修改来源列表、输出目录和高级设置。
再次点击“开始转换”会重试失败或取消的来源；目录重试会重新处理整个目录，
可能为已成功的文件生成编号结果，不提供断点续传。

<details>
<summary>目录检索与文件保存细节</summary>

- 添加目录时只检查路径，开始转换时才读取内容，开始前新增的文件也会被发现。
  检索匹配大小写混合的 OFD/PDF 扩展名，不相关格式会忽略；无法访问的路径计入失败，
  其他可访问目录继续处理。转换过程中请避免移动或新增源文件。
- 重复来源会忽略，添加上级目录会替换已登记的下级来源；
  被所选目录包含的单文件来源也由目录统一处理。
- 检索跳过名为 `转换结果` 的子目录和当前选定的统一输出子目录。
  直接选择 `转换结果` 目录时仍可处理其中的文件。
  递归时不跟随符号链接，直接选择的文件或目录链接会先解析后去重。
- 目录每次分批读取 128 个条目，不建立完整文件队列，内存仍受目录深度和单份文档大小影响。
  每个目录最多保留 100 条错误和诊断详情，超出时保留总数，不累积完整逐文件结果列表。
- 转换先写临时文件，成功并关闭后保存。支持硬链接的文件系统会一次性发布完整结果；
  其他文件系统回退为独占创建后复制，复制期间可能看到正在保存的文件。
  正常失败或取消会清理本次未完成输出，强制结束进程或断电可能留下临时文件或不完整输出。

</details>

### 高级设置

- **PDF 打开密码**：仅选中一份单独添加的 PDF，再填写该文件的密码。
  密码只保存在运行内存中，不写入配置或日志，成功后清空。
  目录内的加密 PDF 会报告失败；可先移除覆盖它的目录来源，再单独添加处理。
  不提供密码破解或权限绕过。
- **OFD → PDF 有损压缩图片**：默认关闭；启用后可能降低画质，且不保证文件一定更小。

右上角“关于”会打开独立窗口，显示程序版本、项目介绍、技术来源和许可证。
发行版显示打包时的版本标签，直接运行源码时显示 `dev`。
项目地址、转换引擎 `zc310/ofd` 和界面框架 `MyGo` 均可点击打开主页；
按 Esc 或点击右下角“关闭”退出。

## 转换限制

不保证完全无损，也不保留原数字签名的有效性。字体替代、复杂透明效果、颜色、
表单和交互内容可能变化。

PDF 导入遇到已报告的近似或缺失时，状态显示“完成但有提示”；
详情最多展开 100 条诊断，并显示未展开的条数。没有诊断也不代表所有内容都已完整保留。
详细范围见引擎的 [PDF 支持清单](https://github.com/zc310/ofd/blob/v0.2.3/docs/PDF-SUPPORT.md)。

## 源码构建

工具链与依赖版本以 [go.mod](go.mod) 为准，目前要求 Go 1.27.3+。
CI 默认安装最新稳定版 Go；Windows 发行包使用下文的专用兼容工具链。
使用固定发布依赖，无需相邻的 OFD 或 MyGo 源码仓库；构建无需 CGO 或 C 编译器。
Linux 运行前需要安装[运行依赖](#linux)，并提供图形显示环境。

```sh
# 运行，可附带文件或目录路径
go run . example.ofd example.pdf documents/

# 本机构建，也可通过 GOOS、GOARCH 交叉编译
mkdir -p /tmp/ofd/ofd-pdf-converter
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
  -o /tmp/ofd/ofd-pdf-converter/converter .
```

文件与目录选择使用 [ncruces/zenity](https://github.com/ncruces/zenity)：
Windows 使用系统对话框，macOS 使用系统自带的 `osascript`，Linux 使用 `zenity`。
对话框在后台等待，程序关闭时传递取消信号。
交叉编译成功不代表对应平台的界面、拖放和文件管理器行为已验证。

## 打包与发布

### 本地打包

便携包脚本需要 Python 3.11+；生成安装包或安装 Windows 兼容工具链需要 Python 3.12+。
不加 `--installers` 时只生成便携包，加上该选项还需要对应的打包工具：

| 平台 | 打包工具 | 说明 |
|------|----------|------|
| Linux | [nFPM v2.49.0](https://github.com/goreleaser/nfpm/releases/tag/v2.49.0) | 生成 DEB/RPM，配置见 [nfpm.yaml](packaging/linux/nfpm.yaml) |
| Windows | NSIS（`makensis`） | 生成 `-setup.exe` |
| macOS | Go、MyGo CLI、`codesign`、`hdiutil`、`plutil`、`lipo` | MyGo 构建、签名并制作 App/DMG，必须在 macOS 上运行 |

使用最新稳定版 Go 安装与 CI 相同的 nFPM（nFPM v2.49.0 至少需要 Go 1.27.4）：

```sh
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
export PATH="$(go env GOPATH)/bin:$PATH"
```

构建便携包和安装包：

```sh
python3 scripts/release.py --os linux --arch arm64 --version v0.1.0 \
  --output /tmp/ofd/ofd-pdf-converter/release --installers

# macOS：MyGo CLI 构建应用和 DMG；Intel 将 arm64 改为 amd64
python3 scripts/release.py --os darwin --arch arm64 --version v0.1.0 \
  --output /tmp/ofd/ofd-pdf-converter/release --installers
```

也可以直接从已有的发行压缩包生成安装包：

```sh
python3 scripts/installers.py --os linux --arch amd64 --version v0.1.0 \
  --archive /tmp/ofd/ofd-pdf-converter/release/ofd-pdf-converter_v0.1.0_linux_amd64.tar.gz \
  --output /tmp/ofd/ofd-pdf-converter/release
```

macOS 打包通过 `go run github.com/egoist/mygo/cmd/mygo@<版本> build`
调用 MyGo CLI，版本自动读取 `go.mod`，无需另行安装。MyGo 负责应用图标、ad-hoc 签名、
DMG 卷图标和 Applications 拖拽布局；下载文件名保持 `ofd-pdf-converter_<版本>_darwin_<架构>.dmg`。
图标、版本、应用标识和 macOS 13 最低版本通过临时配置传入，源码目录不产生配置或构建文件。

macOS 的 MyGo CLI 会从当前检出的源码重新编译。若从已有 `.tar.gz` 制作 DMG，
须检出其 `BUILD-INFO.txt` 记录的相同提交，并传入相同发行版本；不匹配时停止打包。
默认使用 PATH 中的 Go，也可用 `--go /path/to/go` 指定编译器。
原始便携包的构建记录、README、许可和依赖源码链接保存在应用的
`Contents/Resources/Distribution`，安装说明也位于该目录。

nFPM 仅为构建工具，不加入应用依赖，生成 DEB/RPM 无需 `dpkg-deb` 或 `rpmbuild`；
CI 使用 `dpkg-deb` 和 `rpm` 检查产物。预发布版本排序沿用原规则，例如 `v0.2.0-beta.1`
对应 DEB `0.2.0~beta.1`、RPM `0.2.0-0.beta.1`，排在正式版之前。
安装包保留桌面入口、MIME 注册和安装/卸载后的缓存刷新。

<details>
<summary>Windows 兼容工具链与图标资源</summary>

Windows 两种架构的发行包使用固定的
[go-legacy-win7 v1.27.4-1](https://github.com/thongtech/go-legacy-win7/releases/tag/v1.27.4-1)，
引入面向 Windows 7/8/8.1 及早期 Windows 10 的运行时兼容补丁。
Linux、macOS 和 Linux 测试使用官方 Go。
在 Linux amd64 主机上可安装到独立目录后构建 Windows 包：

```sh
python3 scripts/install_legacy_go.py \
  --destination /tmp/ofd/ofd-pdf-converter/go-legacy-win7
python3 scripts/release.py --os windows --arch amd64 --version v0.1.0 \
  --go /tmp/ofd/ofd-pdf-converter/go-legacy-win7/bin/go \
  --output /tmp/ofd/ofd-pdf-converter/release
```

将 `--arch amd64` 改为 `--arch arm64` 可构建 ARM64 包，无需 MinGW。
安装脚本按固定 SHA-256 验证归档，不替换系统 Go；发行脚本设置 `GOTOOLCHAIN=local`，
防止自动切换回官方编译器，并检查兼容工具链生成的 PE 6.1 版本标记。

发行时在临时源码副本中使用 `github.com/akavel/rsrc@v0.10.2`，
将应用图标与 manifest 合并成目标架构的 `.syso` 资源，再编译进 EXE。
资源每次打包时生成，无需提交到仓库；首次运行需下载资源生成工具。
修改图标后可按 [图标说明](assets/README.md) 重新生成资源。

</details>

### 自动发布

[GitHub Actions](https://github.com/zc310/ofd-pdf-converter/actions) 仅在推送 tag 时运行，
普通分支提交及 Pull Request 不触发。流程先运行 Go 测试、竞态检查、`go vet`、
打包脚本测试和 Linux Xvfb 界面测试，通过后构建三种系统、两种架构共 6 个目标。

全部打包成功后，自动创建 GitHub Release，上传 6 个便携包、4 个 Linux 安装包、
2 个 Windows 安装程序、2 个 macOS DMG，以及 `SHA256SUMS.txt`：

```sh
git tag v0.1.0
git push origin v0.1.0
```

任意 tag 均触发发布，含 `-` 的 tag（如 `v0.2.0-beta.1`）标记为预发布。
同名 Release 已存在时会停止，避免覆盖发布文件。流程使用自带的 `GITHUB_TOKEN`，
无需额外配置发布密钥；中间产物保存在 Actions artifacts，默认保留 7 天。
Linux 在对应架构的 Linux runner 上构建，Windows 在 Linux 上交叉编译，
macOS 在 macOS runner 上构建并制作 DMG；均关闭 CGO。

<details>
<summary>发行包内容与源码信息</summary>

便携包和安装包包含程序、图标、README、LICENSE、NOTICE、依赖许可文本，以及：

- `BUILD-INFO.txt`：发行版本、目标平台、源码提交和构建信息。
- `TOOLCHAIN.json`：工具链来源、版本、CGO 状态；兼容工具链还记录归档校验值。
- `DEPENDENCIES.json`：目标平台实际引用的模块及其版本、源码和许可信息。
- `SOURCES.md`：依赖精确源码地址，以及适用的工具链源码与补丁地址。

不附带依赖源码、`go.mod` 或 `go.sum`，也不另行生成源码附件。
重新构建时使用项目仓库中的依赖文件和构建脚本。
scanx 当前版本缺少文件头引用的 LICENSE，包内保留原声明并附上所引用的 FreeType
许可全文，来源在 `SOURCES.md` 中说明。

macOS 的 App 和 DMG 改由 MyGo CLI 制作，随后校验 App 签名、plist、Mach-O 架构、
DMG 和挂载内容，全部验证通过后才替换目标 DMG；
包结构检查不替代目标系统上的实际安装、升级、卸载和运行验证。

</details>

## 开发验证

普通测试使用内存文档和临时目录，不依赖网络或本机样本文件：

```sh
go test ./...
go test -race ./...
go vet ./...
python3 -B -m unittest discover -s scripts -p 'test_*.py' -v
git diff --check
```

打包脚本测试不会安装到系统。Linux 包检查需要 `nfpm`、`dpkg-deb` 和 `rpm`，
缺少工具时跳过对应检查，CI 会安装工具并运行。
`internal/ui` 的 MyGo Tester 默认验证按钮状态、双向转换、相对输出路径、批量移除、
密码关联、取消/关闭清理、文件选择及关于窗口，支持竞态检查。

真实 OpenGL 窗口启动测试默认跳过；Linux 无桌面时可使用 Mesa 和 Xvfb：

```sh
mkdir -p /tmp/ofd/ofd-pdf-converter/tmp
go build -o /tmp/ofd/ofd-pdf-converter/converter .
TMPDIR=/tmp/ofd/ofd-pdf-converter/tmp \
  OFD_GUI_TEST=1 OFD_GUI_APP=/tmp/ofd/ofd-pdf-converter/converter \
  LIBGL_ALWAYS_SOFTWARE=1 \
  xvfb-run -a go test -run TestGUI -count=1 -v .
```

自动测试不能替代目标系统上的中文输入、拖放、多屏 DPI、系统关闭及文件管理器验证。

## 许可与归属

本项目采用 [Apache-2.0](LICENSE)。主要直接依赖为
[MyGo](https://github.com/egoist/mygo)（MIT）、
[ncruces/zenity](https://github.com/ncruces/zenity)（MIT）和
[zc310/ofd](https://github.com/zc310/ofd)（Apache-2.0），归属说明见 [NOTICE](NOTICE)。
依赖版本以 [go.mod](go.mod) 为准；发行脚本按目标平台收集实际引用的模块、许可和源码信息，
依赖变更后需重新核对发行包内容。
图标为本项目原创，源文件见 [assets/icon.svg](assets/icon.svg)。
