# OFD / PDF 转换器 [![Go Reference](https://pkg.go.dev/badge/github.com/zc310/ofd-pdf-converter.svg)](https://pkg.go.dev/github.com/zc310/ofd-pdf-converter)

<img src="assets/icon.svg" alt="双文档和双向箭头组成的应用图标" width="96">

使用 Go 和 [MyGo v0.10.0](https://github.com/egoist/mygo/tree/v0.10.0) 原生 UI 构建的中文桌面小工具，
通过 [zc310/ofd](https://github.com/zc310/ofd) 的公开接口实现 OFD 与 PDF 双向转换。
文件在本机处理，无需上传，也无需安装 Office、Chrome 或 WebView。

## 使用

主窗口默认大小为 900 × 640，可按需要拖动边框调整。

1. 点击“添加文件”通过系统文件对话框多选 OFD、PDF，
   或点击“添加目录”登记一个目录；也可将文件和目录一起拖入窗口。
2. 目录在列表中只占一行，不提前展开文件。重复来源会忽略，添加上级目录会替换已登记的下级来源。
3. 输出目录留空时，每份结果放在对应输入目录下的 `转换结果` 子目录；
   也可以选择或输入统一输出目录。
4. 点击“开始转换”。目录边递归检索边转换，匹配扩展名大小写混合的 OFD/PDF；
   一个文件失败后继续处理其余文件。
5. 选中任务查看完整输入/输出路径、错误和诊断；成功后可打开输出目录。
   点击行选择单项，勾选行首复选框可选择多项，再点击“移除选中”。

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
其中可查看程序版本、项目介绍、技术来源和开源许可证，右下角提供“关闭”按钮；
发行版显示打包时的版本标签，直接运行源码时显示 `dev`。点击项目地址可在默认浏览器中打开：
[github.com/zc310/ofd-pdf-converter](https://github.com/zc310/ofd-pdf-converter)。
转换引擎 `zc310/ofd` 和界面框架 `MyGo` 的名称也可点击，分别打开对应项目主页。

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

运行时显示忙碌动画，完成后显示汇总；不代表当前文件的页面进度。
每个目录最多保留 100 条错误和诊断详情，超出时保留总数，不累积完整逐文件结果列表。

## 转换范围

不保证完全无损，也不保留原数字签名的有效性。字体替代、复杂透明效果、颜色、
表单和交互内容可能变化。PDF 导入遇到已报告的近似或缺失时，状态显示“完成但有提示”；
详情最多展开 100 条诊断，并显示未展开的条数。没有诊断也不代表所有内容都已完整保留。

详细范围见引擎的 [PDF 支持清单](https://github.com/zc310/ofd/blob/v0.2.3/docs/PDF-SUPPORT.md)。

## 运行与构建

工具链要求见 [go.mod](go.mod)（Go 1.27.3 或更新版本）。固定使用发布依赖，
不需要相邻的 OFD 或 MyGo 源码仓库。界面使用 MyGo 的原生 Go 控件，不创建 WebView。
构建无需 CGO 或 C 编译器。Debian/Ubuntu 运行前安装：

```sh
sudo apt install libgtk-3-0 libgl1 fonts-noto-cjk zenity
```

安装依赖后运行：

```sh
go run .
```

可在启动时传入文件或目录路径，如 `go run . example.ofd example.pdf documents/`。
本机构建示例（可通过 `GOOS`、`GOARCH` 交叉编译）：

```sh
mkdir -p /tmp/ofd/ofd-pdf-converter
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
  -o /tmp/ofd/ofd-pdf-converter/converter .
```

Windows 发行包使用固定的
[go-legacy-win7 v1.27.4-1](https://github.com/thongtech/go-legacy-win7/releases/tag/v1.27.4-1)
编译，以引入面向 Windows 7/8/8.1 及早期 Windows 10 的运行时兼容补丁。
Linux、macOS 和 Linux 测试使用官方 Go。Windows 发行包继续保留旧系统兼容构建：
用户已反馈使用该工具链打包的 amd64 版本在 Windows 7、Windows 8、Windows 8.1 可运行。
MyGo 官方运行要求仍为 Windows 10/11；旧系统下的全部功能尚待验证。
本地可在 Linux amd64 主机上安装到独立目录并构建 Windows 包（安装脚本需 Python 3.12+）：

```sh
python3 scripts/install_legacy_go.py \
  --destination /tmp/ofd/ofd-pdf-converter/go-legacy-win7
python3 scripts/release.py --os windows --arch amd64 --version v0.1.0 \
  --go /tmp/ofd/ofd-pdf-converter/go-legacy-win7/bin/go \
  --output /tmp/ofd/ofd-pdf-converter/release
```

将 `--arch amd64` 改为 `--arch arm64` 可构建 Windows ARM64 包，无需 MinGW。
安装脚本按发布页的固定 SHA-256 验证归档，不替换系统 Go；打包脚本使用明确选择的
`go` 路径并设置 `GOTOOLCHAIN=local`，防止自动切换回官方编译器。
包内 `TOOLCHAIN.json` 和 `BUILD-INFO.txt` 记录工具链来源、版本及归档校验值，
并记录 CGO 已关闭；`SOURCES.md` 提供对应源码和补丁地址。

运行环境：

| 平台 | 运行条件 |
|------|----------|
| Linux | 需要 glibc、GTK 3 和 OpenGL；文件选择需要 `zenity`，打开目录需要 `xdg-open`。 |
| Windows | MyGo 原生 UI 使用 Direct3D 11；amd64 发行包保留旧系统兼容，用户反馈 Windows 7、Windows 8、Windows 8.1 可运行。旧系统下的全部功能尚待验证；ARM64 面向 Windows 10/11 on ARM。 |
| macOS | 本项目安装包仍设定 macOS 13+；DMG 内提供 `.app`，使用 ad-hoc 签名，未进行 Developer ID 签名或 Apple 公证，真实桌面启动仍需验证。 |

Debian/Ubuntu 安装包会声明 GTK 3、OpenGL 和 zenity 等运行库依赖，推荐安装中文字体
（例如 `fonts-noto-cjk`）。
文件与目录选择统一使用 [ncruces/zenity](https://github.com/ncruces/zenity)：
Windows 使用系统对话框，macOS 使用系统自带的 `osascript`，Linux 需要 `zenity` 命令。
对话框在后台等待，并随程序关闭传递取消信号；Windows/macOS 关联主窗口，
Linux 不将 MyGo 的 GTK 指针误作 zenity 的 X11 窗口 ID。
交叉编译成功不代表已验证对应平台的界面、拖放和文件管理器行为。

## CI 与自动发布

[GitHub Actions](https://github.com/zc310/ofd-pdf-converter/actions) 仅在推送新 tag 时
运行 Go 测试、竞态检查、`go vet` 和 Linux Xvfb 界面测试；
全部通过后构建 Linux、Windows、macOS 的 amd64、arm64 共 6 种目标，
每次发布包含 6 个便携压缩包、4 个 Linux 安装包、2 个 Windows 安装程序和 2 个 macOS DMG。
普通分支提交及 Pull Request 不触发工作流。tag 构建的中间产物保存在
Actions artifacts 中，默认保留 7 天，最终安装包发布到 GitHub Release。
Windows 两种架构均使用上述固定兼容工具链；其他平台使用 `setup-go` 安装的官方 Go。

推送新 tag 会在全部平台打包成功后自动创建
[GitHub Release](https://github.com/zc310/ofd-pdf-converter/releases)，上传全部 14 个文件和
`SHA256SUMS.txt`，例如：

```sh
git tag v0.1.0
git push origin v0.1.0
```

任意 tag 均触发发布；含 `-` 的 tag（例如 `v0.2.0-beta.1`）标记为预发布。
流程使用仓库自带的 `GITHUB_TOKEN`，无需额外配置发布密钥。
同名 Release 已存在时会停止，避免覆盖已发布的文件。

| 平台 | 架构 | 发行包 |
|------|------|--------|
| Linux | amd64、arm64 | `.deb`、`.rpm` 和便携 `.tar.gz` |
| Windows | amd64、arm64 | `-setup.exe` 安装程序和便携 `.zip` |
| macOS（文件名为 darwin） | amd64、arm64 | 含 `.app` 的 `.dmg` 和便携 `.tar.gz` |

安装方式：

- Debian/Ubuntu：`sudo apt install ./ofd-pdf-converter_<版本>_linux_amd64.deb`；
  Fedora 等 RPM 系统：`sudo dnf install ./ofd-pdf-converter_<版本>_linux_amd64.rpm`。
  ARM64 使用对应 arm64 包。包管理器安装 GTK 3、OpenGL 等依赖；开始菜单提供带图标的应用入口，
  程序位于 `/opt/ofd-pdf-converter`，`/usr/bin/ofd-pdf-converter` 为启动链接。
- Windows：运行对应架构的 `-setup.exe`，安装到当前用户目录，创建开始菜单和桌面快捷方式，
  并提供卸载入口；无需管理员权限。不会改写默认 PDF/OFD 打开方式。
  卸载只清理安装包内的文件，用户在安装目录额外保存的文件不会递归删除。
- macOS：打开 DMG，将 `OFD PDF Converter.app` 拖到 `Applications`。
  包内含应用图标、权限设置和所需的依赖许可文档；安装包仅做 ad-hoc 签名，未公证，
  系统可能提示无法验证开发者。只能在确认来源后按系统提示打开，不修改系统安全设置。
  卸载可将应用移到废纸篓。

Linux 安装包使用固定版本的 [nFPM v2.49.0](https://github.com/goreleaser/nfpm/releases/tag/v2.49.0)
构建，配置见 [packaging/linux/nfpm.yaml](packaging/linux/nfpm.yaml)；
CI 使用 `dpkg-deb` 和 `rpm` 检查产物。Windows 安装程序使用 NSIS，
macOS DMG 在 GitHub 的 macOS runner 上使用 `codesign` 和 `hdiutil` 构建，
并验证 App 签名、plist、DMG 及挂载内容。DMG 只有全部构建成功后才一同发布。
上述校验不替代在每个目标系统上的实际安装和运行测试。

便携包及安装包包含程序、图标、README、LICENSE、NOTICE、构建及工具链信息、
依赖版本及许可文本，不包含依赖源码或 `go.mod`、`go.sum`。
`SOURCES.md` 提供精确依赖源码地址，不另行生成源码附件；
重新构建时使用项目仓库中的 `go.mod`、`go.sum` 和构建脚本。
scanx 当前版本缺少文件头引用的 LICENSE，程序包保留原声明并附上所引用的 FreeType
许可全文，来源在 `SOURCES.md` 中说明。
Windows 程序和安装程序未做代码签名，macOS 尚未进行 Developer ID 签名或公证。
CI 在对应架构的 Linux runner 上构建 Linux，在 Linux 上使用兼容 Go 工具链
构建 Windows，在 macOS 上构建两个 macOS 架构，再制作 DMG；均关闭 CGO。
图标为本项目原创，源文件见 [assets/icon.svg](assets/icon.svg)，应用、安装包和桌面入口共用。

本地打包使用相同脚本（Python 3.11 或更新版本），例如：

```sh
python3 scripts/release.py --os linux --arch arm64 --version v0.1.0 \
  --output /tmp/ofd/ofd-pdf-converter/release --installers
```

`--installers` 需要对应打包工具：Linux 为 `nfpm`；
Windows 为 `makensis`；macOS 为本机的 `codesign`、`hdiutil`、`plutil`。
安装包脚本使用 Python 3.12 或更新版本。
Linux 的 DEB/RPM 生成无需 `dpkg-deb` 或 `rpmbuild`，两种架构共用同一配置，
保留原有安装路径、依赖、桌面入口及安装/卸载后的缓存刷新。
版本仍沿用原规则：例如 `v0.2.0-beta.1` 对应 DEB `0.2.0~beta.1`、
RPM `0.2.0-0.beta.1`，排在正式版之前。
可通过以下命令安装与 CI 相同的 nFPM（需要 Go 1.27.4+，默认允许 Go 自动下载工具链）；
nFPM 仅为构建工具，不加入应用依赖：

```sh
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
export PATH="$(go env GOPATH)/bin:$PATH"
```

也可以对已有发行压缩包运行以下命令，仅生成安装包：

```sh
python3 scripts/installers.py --os linux --arch amd64 --version v0.0.2 \
  --archive /tmp/ofd/ofd-pdf-converter/release/ofd-pdf-converter_v0.0.2_linux_amd64.tar.gz \
  --output /tmp/ofd/ofd-pdf-converter/release
```

Windows 发行时使用临时源码副本，通过固定版本的 `github.com/akavel/rsrc@v0.10.2`
将应用图标与 manifest 合并为目标架构的 `.syso` 资源，再编译进 EXE。
资源在每次打包时生成，无需提交到仓库；首次运行需要下载资源生成工具。
原目录及普通 `go run .` 不受影响。发行程序关闭 CGO，由 Go 内部链接器生成产物，
并检查兼容版 Go 生成的 PE 6.1 版本标记。
修改图标后可按 [图标说明](assets/README.md) 重新生成资源，CI 无需额外安装图像工具。

## 验证

普通测试使用内存生成的文档和临时目录，不依赖网络或本机样本文件：

```sh
go test ./...
go test -race ./...
go vet ./...
git diff --check
```

打包脚本测试使用临时目录，不安装到系统；Linux 包检查需要 `nfpm`、`dpkg-deb` 和 `rpm`，
缺少工具时跳过相应检查，CI 会安装工具并运行：

```sh
python3 -B -m unittest discover -s scripts -p 'test_*.py' -v
```

`internal/ui` 中的 MyGo Tester 验证按钮状态、双向转换、相对输出路径、批量移除、
密码关联、取消/关闭清理、文件选择及关于窗口；这些测试默认运行并支持竞态检查。
另有使用真实 OpenGL 驱动的窗口启动测试，默认跳过。Linux 无桌面时可使用 Mesa 和 Xvfb：

```sh
mkdir -p /tmp/ofd/ofd-pdf-converter/preview /tmp/ofd/ofd-pdf-converter/tmp
go build -o /tmp/ofd/ofd-pdf-converter/converter .
TMPDIR=/tmp/ofd/ofd-pdf-converter/tmp \
  OFD_GUI_TEST=1 OFD_GUI_APP=/tmp/ofd/ofd-pdf-converter/converter \
  LIBGL_ALWAYS_SOFTWARE=1 \
  xvfb-run -a go test -run TestGUI -count=1 -v .
```

自动界面测试不能替代各目标系统上的中文输入、拖放、多屏 DPI、系统关闭及文件管理器验证。

## 许可

本项目采用 [Apache-2.0](LICENSE)。主要直接依赖为 MyGo（MIT）、
ncruces/zenity（MIT）和 zc310/ofd（Apache-2.0），归属说明见 [NOTICE](NOTICE)。
发行脚本按目标平台收集实际引用模块及其许可证、NOTICE、内置资源归属和源码获取信息；
依赖变更后应重新核对归属与发行包内容。
