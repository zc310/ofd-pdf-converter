// Package convert 提供与界面无关的 OFD/PDF 转换及安全输出管理。
package convert

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zc310/ofd-pdf-converter/internal/scan"
	"github.com/zc310/ofd/pkg/converter"
	_ "github.com/zc310/ofd/pkg/converter/import/pdf"
)

// Request 描述一份文件的转换。OutputDir 为空时使用输入目录下的默认结果目录。
// RelativeDir 为指定 OutputDir 时保留的相对子目录，必须是本地相对路径。
// Password 仅用于打开 PDF，不写入配置或日志。
type Request struct {
	Input     string
	OutputDir string
	// DefaultOutputDir 可选择 scan.DefaultOutputDir 或 scan.EnglishOutputDir；空值使用前者。
	DefaultOutputDir string
	RelativeDir      string
	Password         string
	LossyImages      bool
}

// Result 包含已保存的路径及引擎报告的诊断。尚未保存时 Output 为空；
// 若发布成功后临时文件清理失败，则保留 Output 并同时返回错误。
// Diagnostics 最多保留 100 条，DiagnosticCount 为诊断总数。
type Result struct {
	Output          string
	Diagnostics     []converter.PDFImportDiagnostic
	DiagnosticCount int
}

type encoder func(context.Context, Request, io.Writer, func(converter.PDFImportDiagnostic)) error

// Direction 按文件扩展名确定互转方向，接受大小写混合的扩展名。
func Direction(path string) (from, to string, err error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ofd":
		return "ofd", "pdf", nil
	case ".pdf":
		return "pdf", "ofd", nil
	default:
		return "", "", errors.New("请选择 .ofd 或 .pdf 文件")
	}
}

// Convert 转换单个文件。已有文件永不覆盖，重名时追加“ (1)”等序号。
// 转换和关闭临时文件成功后才保存结果；失败或取消时清理本次创建的文件。
func Convert(ctx context.Context, req Request) (Result, error) {
	return convert(ctx, req, encode)
}

func encode(ctx context.Context, req Request, output io.Writer, report func(converter.PDFImportDiagnostic)) error {
	from, to, err := Direction(req.Input)
	if err != nil {
		return err
	}
	return converter.Convert(ctx, from, to, req.Input, output,
		converter.WithPassword(req.Password),
		converter.PDFLossyImages(req.LossyImages),
		converter.WithPDFImportOptions(converter.PDFImportOptions{OnDiagnostic: report}))
}

func convert(ctx context.Context, req Request, encode encoder) (result Result, err error) {
	if err := ctx.Err(); err != nil {
		return result, err
	}
	_, to, err := Direction(req.Input)
	if err != nil {
		return result, err
	}
	input, err := filepath.Abs(req.Input)
	if err != nil {
		return result, fmt.Errorf("解析输入路径：%w", err)
	}
	info, err := os.Stat(input)
	if err != nil {
		return result, fmt.Errorf("读取输入文件：%w", err)
	}
	if !info.Mode().IsRegular() {
		return result, errors.New("输入必须是普通文件，不支持文件夹")
	}
	req.Input = input
	dir := req.OutputDir
	if dir == "" {
		name, err := defaultOutputDir(req.DefaultOutputDir)
		if err != nil {
			return result, err
		}
		dir = filepath.Join(filepath.Dir(input), name)
	} else if req.RelativeDir != "" {
		if !filepath.IsLocal(req.RelativeDir) {
			return result, errors.New("输出子目录必须位于指定的输出目录中")
		}
		dir = filepath.Join(dir, req.RelativeDir)
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return result, fmt.Errorf("解析输出目录：%w", err)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return result, fmt.Errorf("创建输出目录：%w", err)
	}
	temp, err := os.CreateTemp(dir, ".ofd-pdf-*")
	if err != nil {
		return result, fmt.Errorf("创建临时文件：%w", err)
	}
	tempPath := temp.Name()
	defer func() {
		// 即使引擎发生 panic，也关闭并删除未发布的临时文件。
		if temp != nil {
			_ = temp.Close()
		}
		if cleanupErr := os.Remove(tempPath); cleanupErr != nil && !errors.Is(cleanupErr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("清理临时文件：%w", cleanupErr))
		}
	}()
	err = encode(ctx, req, temp, func(d converter.PDFImportDiagnostic) {
		result.DiagnosticCount++
		if len(result.Diagnostics) < 100 {
			result.Diagnostics = append(result.Diagnostics, d)
		}
	})
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	temp = nil
	// 取消保留原始 context 错误，其他路径同时检查转换和关闭错误。
	if canceled := ctx.Err(); canceled != nil {
		return result, canceled
	}
	if err = errors.Join(err, closeErr); err != nil {
		return result, fmt.Errorf("转换失败：%w", err)
	}
	base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
	output, err := publish(ctx, tempPath, dir, base, "."+to)
	if err != nil {
		return result, err
	}
	result.Output = output
	return result, nil
}

func defaultOutputDir(name string) (string, error) {
	switch name {
	case "", scan.DefaultOutputDir:
		return scan.DefaultOutputDir, nil
	case scan.EnglishOutputDir:
		return name, nil
	default:
		return "", errors.New("无效的默认输出目录名称")
	}
}

func publish(ctx context.Context, source, dir, base, ext string) (string, error) {
	for n := 0; ; n++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		name := base + ext
		if n > 0 {
			name = fmt.Sprintf("%s (%d)%s", base, n, ext)
		}
		target := filepath.Join(dir, name)
		// 硬链接一次性发布完整内容，且不会替换已有文件或符号链接。
		if err := os.Link(source, target); err == nil {
			return target, nil
		} else if errors.Is(err, os.ErrExist) {
			continue
		}
		// FAT、部分网络盘等不支持硬链接；独占创建后复制，同样不覆盖。
		// 复制期间可能看到正在保存的文件，失败或取消后将其移除。
		err := copyExclusive(ctx, source, target)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("保存输出文件：%w", err)
		}
		return target, nil
	}
}

func copyExclusive(ctx context.Context, source, target string) (err error) {
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	saved := false
	defer func() {
		if !saved {
			_ = dst.Close()
			if cleanupErr := os.Remove(target); cleanupErr != nil && !errors.Is(cleanupErr, os.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf("清理未完成输出：%w", cleanupErr))
			}
		}
	}()
	_, err = io.Copy(contextWriter{ctx, dst}, src)
	if err == nil {
		err = dst.Sync()
	}
	err = errors.Join(err, dst.Close())
	if canceled := ctx.Err(); canceled != nil {
		return canceled
	}
	if err != nil {
		return err
	}
	saved = true
	return nil
}

type contextWriter struct {
	ctx context.Context
	io.Writer
}

func (w contextWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.Writer.Write(p)
}
