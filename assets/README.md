# 应用图标

`icon.svg` 为本项目原创设计，采用项目的 Apache-2.0 许可证。
双文档和相向箭头表示 OFD/PDF 互转，深蓝底配青绿、暖橙，避免依赖小字辨认格式。

仓库保留 `icon.png`、`icon.ico` 和 `icon.icns`。
Windows 发行脚本在每次打包时，使用固定版本的 `github.com/akavel/rsrc@v0.10.2`，
将 `icon.ico` 与 `packaging/windows/app.manifest` 合并为目标架构的 `.syso` 资源。
资源只生成在临时构建副本中，无需提交，也不影响普通 `go run .`。
修改设计后，在安装 Pillow、CairoSVG 的开发环境中运行：

```sh
python3 scripts/icons.py
```

CI 直接使用仓库中的 PNG、ICO 和 ICNS；Windows 资源生成只需 Go，
首次运行时需要下载固定版本的资源生成工具。普通 Go 构建不需要图像工具。
