package convert

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/zc310/ofd/pkg/converter"
	"github.com/zc310/ofd/pkg/creator"
	"github.com/zc310/ofd/pkg/reader"
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s：内容 %q，错误 %v，期望 %q", path, got, err, want)
	}
}

func assertNoTemp(t *testing.T, dir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, ".ofd-pdf-*"))
	if err != nil || len(files) != 0 {
		t.Fatalf("临时文件未清理：%v，%v", files, err)
	}
}

func TestDirection(t *testing.T) {
	for _, tc := range []struct{ path, from, to string }{
		{"发票.OFD", "ofd", "pdf"},
		{"合同.PdF", "pdf", "ofd"},
	} {
		from, to, err := Direction(tc.path)
		if err != nil || from != tc.from || to != tc.to {
			t.Fatalf("%s：%s → %s，%v", tc.path, from, to, err)
		}
	}
	if _, _, err := Direction("文件.txt"); err == nil {
		t.Fatal("应拒绝不支持的格式")
	}
}

// 使用内存生成两页矢量 OFD，验证两个真实引擎入口、默认目录和重名保护。
func TestConvertRoundTrip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "图形.OFD")
	page := creator.Page{Items: []creator.Item{
		creator.Path{X: 20, Y: 20, Width: 60, Height: 40,
			Data: "M 0 0 L 60 0 L 60 40 L 0 40 C",
			Fill: true, FillColor: &creator.Color{R: 30, G: 110, B: 200}},
	}}
	data, err := creator.Marshal(creator.Document{ID: "roundtrip-test", Title: "互转测试", PageSize: creator.A4, Pages: []creator.Page{page, page}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "转换结果")
	if err := os.Mkdir(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(outDir, "图形.pdf")
	writeFile(t, existing, "已有输出")
	pdf, err := Convert(t.Context(), Request{Input: input})
	if err != nil {
		t.Fatal(err)
	}
	if pdf.Output != filepath.Join(outDir, "图形 (1).pdf") {
		t.Fatalf("输出路径：%s", pdf.Output)
	}
	pdfData, err := os.ReadFile(pdf.Output)
	if err != nil || !bytes.HasPrefix(pdfData, []byte("%PDF-")) {
		t.Fatalf("PDF 输出无效：%v", err)
	}
	ofd, err := Convert(t.Context(), Request{Input: pdf.Output, OutputDir: outDir})
	if err != nil {
		t.Fatal(err)
	}
	r, err := reader.Open(ofd.Output)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if r.PageCount() != 2 {
		t.Fatalf("往返转换后页数：%d", r.PageCount())
	}
	assertFile(t, existing, "已有输出")
	unchanged, err := os.ReadFile(input)
	if err != nil || !bytes.Equal(unchanged, data) {
		t.Fatal("输入文件被改变")
	}
	assertNoTemp(t, outDir)
}

func TestFailureAndCancellationCleanPartialOutput(t *testing.T) {
	for _, mode := range []string{"失败", "转换中取消", "开始前取消"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "合同.ofd")
			existing := filepath.Join(dir, "合同.pdf")
			writeFile(t, input, "原始输入")
			writeFile(t, existing, "已有输出")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "开始前取消" {
				cancel()
			}
			failure := errors.New("引擎写出中途失败")
			called := false
			result, err := convert(ctx, Request{Input: input, OutputDir: dir},
				func(_ context.Context, _ Request, w io.Writer, _ func(converter.PDFImportDiagnostic)) error {
					called = true
					_, _ = io.WriteString(w, "不完整输出")
					if mode == "转换中取消" {
						cancel()
						return nil // 即使引擎尚未返回取消，应用也不能发布输出。
					}
					return failure
				})
			want := failure
			if mode != "失败" {
				want = context.Canceled
			}
			if !errors.Is(err, want) || result.Output != "" {
				t.Fatalf("结果：%+v，错误：%v", result, err)
			}
			if mode == "开始前取消" && called {
				t.Fatal("已取消的请求不应调用引擎")
			}
			assertFile(t, input, "原始输入")
			assertFile(t, existing, "已有输出")
			assertNoTemp(t, dir)
			files, _ := os.ReadDir(dir)
			if len(files) != 2 {
				t.Fatalf("残留未完成输出：%v", files)
			}
		})
	}
}

func TestConcurrentOutputNamesNeverOverwrite(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "合同.ofd")
	writeFile(t, input, "原始输入")
	writeFile(t, filepath.Join(dir, "合同.pdf"), "已有输出")
	var wg sync.WaitGroup
	outputs := make(chan string, 6)
	for range 6 {
		wg.Go(func() {
			result, err := convert(t.Context(), Request{Input: input, OutputDir: dir},
				func(_ context.Context, _ Request, w io.Writer, _ func(converter.PDFImportDiagnostic)) error {
					_, err := io.WriteString(w, "完整输出")
					return err
				})
			if err != nil {
				t.Error(err)
				return
			}
			outputs <- result.Output
		})
	}
	wg.Wait()
	close(outputs)
	names := make(map[string]bool)
	for path := range outputs {
		if names[path] {
			t.Fatalf("并发任务使用了同一路径：%s", path)
		}
		names[path] = true
		assertFile(t, path, "完整输出")
	}
	if len(names) != 6 {
		t.Fatalf("只成功保存了 %d 份文件", len(names))
	}
	assertFile(t, filepath.Join(dir, "合同.pdf"), "已有输出")
	assertNoTemp(t, dir)
}

func TestOutputCloseErrorDoesNotPublish(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "合同.ofd")
	writeFile(t, input, "原始输入")
	result, err := convert(t.Context(), Request{Input: input, OutputDir: dir},
		func(_ context.Context, _ Request, w io.Writer, _ func(converter.PDFImportDiagnostic)) error {
			_, _ = io.WriteString(w, "引擎已写入")
			// 模拟输出句柄提前失效，应用仍必须检查同步和关闭错误。
			return w.(io.Closer).Close()
		})
	if err == nil || result.Output != "" {
		t.Fatalf("不应发布关闭失败的输出：%+v，%v", result, err)
	}
	assertNoTemp(t, dir)
	if _, err := os.Stat(filepath.Join(dir, "合同.pdf")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("关闭失败后仍发布了输出：%v", err)
	}
}

func TestCopyFallbackProtectsExistingAndCleansCancellation(t *testing.T) {
	dir := t.TempDir()
	source, target := filepath.Join(dir, "source"), filepath.Join(dir, "target")
	writeFile(t, source, "完整内容")
	if err := copyExclusive(t.Context(), source, target); err != nil {
		t.Fatal(err)
	}
	assertFile(t, target, "完整内容")
	writeFile(t, source, "另一个任务的内容")
	if err := copyExclusive(t.Context(), source, target); !errors.Is(err, os.ErrExist) {
		t.Fatalf("应独占创建输出：%v", err)
	}
	assertFile(t, target, "完整内容")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	canceledTarget := filepath.Join(dir, "canceled")
	if err := copyExclusive(ctx, source, canceledTarget); !errors.Is(err, context.Canceled) {
		t.Fatalf("应保留取消错误：%v", err)
	}
	if _, err := os.Stat(canceledTarget); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("取消后残留输出：%v", err)
	}
}

func TestDiagnosticsBoundedAndFailedSave(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "文档.pdf")
	writeFile(t, input, "输入")
	result, err := convert(t.Context(), Request{Input: input},
		func(_ context.Context, _ Request, w io.Writer, report func(converter.PDFImportDiagnostic)) error {
			for range 120 {
				report(converter.PDFImportDiagnostic{Code: "test", Page: 1, Message: "近似转换"})
			}
			_, err := io.WriteString(w, "完整内容")
			return err
		})
	if err != nil || result.DiagnosticCount != 120 || len(result.Diagnostics) != 100 {
		t.Fatalf("诊断结果：%+v，%v", result, err)
	}
	blocked := filepath.Join(dir, "不是目录")
	writeFile(t, blocked, "保留内容")
	if _, err := Convert(t.Context(), Request{Input: input, OutputDir: blocked}); err == nil {
		t.Fatal("应报告输出目录不可用")
	}
	assertFile(t, blocked, "保留内容")
}

func TestRelativeOutputDirectory(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "合同.pdf")
	writeFile(t, input, "输入")
	encode := func(_ context.Context, _ Request, w io.Writer, _ func(converter.PDFImportDiagnostic)) error {
		_, err := io.WriteString(w, "完整输出")
		return err
	}
	output := filepath.Join(root, "output")
	result, err := convert(t.Context(), Request{
		Input: input, OutputDir: output, RelativeDir: filepath.Join("部门", "合同"),
	}, encode)
	want := filepath.Join(output, "部门", "合同", "合同.ofd")
	if err != nil || result.Output != want {
		t.Fatalf("未保留相对目录：%+v，%v", result, err)
	}
	assertFile(t, want, "完整输出")
	// 默认输出仍位于原文件旁，不额外重复输入目录结构。
	result, err = convert(t.Context(), Request{Input: input, RelativeDir: filepath.Join("部门", "合同")}, encode)
	if err != nil || result.Output != filepath.Join(root, "转换结果", "合同.ofd") {
		t.Fatalf("默认输出路径错误：%+v，%v", result, err)
	}
	for _, relative := range []string{filepath.Join("..", "escape"), filepath.Join(string(filepath.Separator), "absolute")} {
		result, err := convert(t.Context(), Request{Input: input, OutputDir: output, RelativeDir: relative}, encode)
		if err == nil || result.Output != "" {
			t.Fatalf("不应允许输出子目录越界 %q：%+v，%v", relative, result, err)
		}
	}
}
