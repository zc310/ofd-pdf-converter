package convert

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/zc310/ofd-pdf-converter/internal/scan"
)

// StreamProgress 是可覆盖的进度快照，不持有所有已处理文件的记录。
type StreamProgress struct {
	Input                     string
	Succeeded, Warned, Failed int
	DiagnosticCount           int
}

// StreamSummary 保存计数和最多 100 条错误/诊断详情。
type StreamSummary struct {
	StreamProgress
	LastResult  Result
	OutputDir   string
	Details     []string
	DetailCount int
}

// RunStream 对一份来源边检索边转换，不预先收集目录中的文件列表。
// 目录重试会重新遍历，已完成的输出仍受重名保护，不提供断点续传。
func RunStream(ctx context.Context, source scan.Source, req Request, progress func(StreamProgress)) (StreamSummary, error) {
	return runStream(ctx, source, req, progress, Convert)
}

func runStream(ctx context.Context, source scan.Source, req Request, progress func(StreamProgress),
	run func(context.Context, Request) (Result, error)) (summary StreamSummary, err error) {
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	summary.Input = source.Path
	defer func() {
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && summary.Failed == 0 {
			summary.Failed = 1
			summary.DetailCount++
			summary.Details = append(summary.Details, fmt.Sprintf("%s：%v", source.Path, err))
		}
	}()
	source.Path, err = scan.OutputPath(source.Path)
	if err != nil {
		return summary, fmt.Errorf("解析来源路径：%w", err)
	}
	output := ""
	if req.OutputDir != "" {
		output, err = scan.OutputPath(req.OutputDir)
		if err != nil {
			return summary, fmt.Errorf("解析输出目录：%w", err)
		}
		// 输出等于源目录或位于其上级时，流式检索可能再次遇到新产物。
		if source.Directory && scan.Contains(output, source.Path) {
			return summary, errors.New("输出目录不能等于源目录或其上级；请选择源目录外的位置或独立输出子目录")
		}
	}
	summary.OutputDir = output
	if output == "" {
		if source.Directory {
			summary.OutputDir = source.Path
		} else {
			name, nameErr := defaultOutputDir(req.DefaultOutputDir)
			if nameErr != nil {
				return summary, nameErr
			}
			summary.OutputDir = filepath.Join(filepath.Dir(source.Path), name)
		}
	}
	addDetail := func(text string) {
		summary.DetailCount++
		if len(summary.Details) < 100 {
			summary.Details = append(summary.Details, text)
		}
	}
	emit := func() {
		if progress != nil {
			progress(summary.StreamProgress)
		}
	}
	var fileErr error
	visit := func(file scan.File) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		summary.Input = file.Path
		emit()
		request := req
		request.Input, request.RelativeDir, request.OutputDir = file.Path, file.RelativeDir, output
		result, err := run(ctx, request)
		fileErr = err
		summary.LastResult = result
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		switch {
		case err != nil:
			summary.Failed++
			addDetail(fmt.Sprintf("%s：%v", file.Path, err))
		case result.DiagnosticCount > 0:
			summary.Warned++
		default:
			summary.Succeeded++
		}
		summary.DiagnosticCount += result.DiagnosticCount
		for _, d := range result.Diagnostics {
			addDetail(fmt.Sprintf("%s 第 %d 页 [%s] %s", file.Path, d.Page, d.Code, d.Message))
		}
		summary.DetailCount += result.DiagnosticCount - len(result.Diagnostics)
		emit()
		return nil
	}
	if !source.Directory {
		err = visit(scan.File{Path: source.Path})
		if err == nil {
			err = fileErr
		}
	} else {
		err = scan.Walk(ctx, source.Path, output, visit, func(issue scan.Issue) {
			summary.Failed++
			addDetail(fmt.Sprintf("%s：%v", issue.Path, issue.Err))
			emit()
		})
	}
	return summary, err
}
