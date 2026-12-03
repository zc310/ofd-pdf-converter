package scan

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// Source 是用户直接添加的文件或目录。目录在转换开始后才展开。
type Source struct {
	Path      string
	Directory bool
}

// 默认结果目录在各语言模式下都跳过，防止切换语言后重复转换。
const (
	DefaultOutputDir = "转换结果"
	EnglishOutputDir = "Conversion Results"
)

// Resolve 只检查直接选择的路径，不枚举目录内容。
func Resolve(ctx context.Context, paths []string) ([]Source, []Issue, error) {
	var sources []Source
	var issues []Issue
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return sources, issues, err
		}
		abs, err := filepath.Abs(path)
		if err == nil {
			abs, err = filepath.EvalSymlinks(abs)
		}
		var info os.FileInfo
		if err == nil {
			info, err = os.Stat(abs)
		}
		if err == nil && !info.IsDir() && (!info.Mode().IsRegular() || !supported(abs)) {
			err = errors.New("请选择 OFD、PDF 文件或目录")
		}
		if err != nil {
			issues = append(issues, Issue{Path: path, Err: err})
			continue
		}
		sources = append(sources, Source{Path: abs, Directory: info.IsDir()})
	}
	return sources, issues, ctx.Err()
}

// Contains 判断目录是否包含路径，比较以当前平台的路径规则为准。
func Contains(dir, path string) bool {
	relative, err := filepath.Rel(pathKey(dir), pathKey(path))
	return err == nil && (relative == "." || filepath.IsLocal(relative))
}

// Covered 判断来源是否已由另一来源覆盖。
func Covered(by, source Source) bool {
	return pathKey(by.Path) == pathKey(source.Path) || by.Directory && Contains(by.Path, source.Path)
}

// OutputPath 规范化可能尚未创建的输出目录，解析已有父目录中的符号链接。
func OutputPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	var tail []string
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		tail = append(tail, filepath.Base(path))
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		path = parent
	}
}

// Walk 分批读取目录，发现文件后同步调用 visit，等待其处理完再继续检索。
// 不收集全部文件或全局去重表；空间占用取决于目录深度，每层最多缓存 128 个条目。
// 内部符号链接及输出子目录会跳过。visit 返回错误时立即停止。
func Walk(ctx context.Context, root, output string, visit func(File) error, issue func(Issue)) error {
	report := func(path string, err error) {
		if issue != nil {
			issue(Issue{Path: path, Err: err})
		}
	}
	var walk func(string) error
	walk = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		handle, err := os.Open(dir)
		if err != nil {
			report(dir, err)
			return nil
		}
		defer handle.Close()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			entries, readErr := handle.ReadDir(128)
			for _, entry := range entries {
				if err := ctx.Err(); err != nil {
					return err
				}
				path := filepath.Join(dir, entry.Name())
				if entry.Type()&os.ModeSymlink != 0 {
					continue
				}
				if entry.IsDir() {
					if pathKey(entry.Name()) == pathKey(DefaultOutputDir) ||
						pathKey(entry.Name()) == pathKey(EnglishOutputDir) ||
						output != "" && pathKey(path) == pathKey(output) {
						continue
					}
					if err := walk(path); err != nil {
						return err
					}
				} else if supported(path) {
					info, err := entry.Info()
					if err != nil {
						report(path, err)
						continue
					}
					if !info.Mode().IsRegular() {
						continue
					}
					relative, err := filepath.Rel(root, dir)
					if err != nil {
						report(path, err)
						continue
					}
					if relative == "." {
						relative = ""
					}
					if err := visit(File{Path: path, RelativeDir: relative}); err != nil {
						return err
					}
				}
			}
			if readErr != nil {
				if !errors.Is(readErr, io.EOF) {
					report(dir, readErr)
				}
				return ctx.Err()
			}
		}
	}
	return walk(root)
}
