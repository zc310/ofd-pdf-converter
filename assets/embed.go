// Package assets 保存应用图标及其 SVG 设计源文件。
package assets

import _ "embed"

// IconPNG 是窗口及关于界面使用的应用图标。
//
//go:embed icon.png
var IconPNG []byte
