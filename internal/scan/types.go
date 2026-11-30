// Package scan 提供来源检查和分批读取目录的流式检索。
package scan

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Issue 描述无法访问的路径；其他可访问路径仍会继续处理。
type Issue struct {
	Path string
	Err  error
}

// File 包含绝对路径及相对于所选根目录的父目录。
type File struct {
	Path        string
	RelativeDir string
}

func supported(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".ofd" || ext == ".pdf"
}

func pathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}
