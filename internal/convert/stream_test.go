package convert

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/zc310/ofd-pdf-converter/internal/scan"
)

func TestStreamContinuesAndBoundsDetails(t *testing.T) {
	root := t.TempDir()
	for i := range 300 {
		writeFile(t, filepath.Join(root, fmt.Sprintf("%04d.pdf", i)), "输入")
	}
	calls := 0
	summary, err := runStream(t.Context(), scan.Source{Path: root, Directory: true}, Request{}, nil,
		func(context.Context, Request) (Result, error) {
			calls++
			if calls == 1 {
				return Result{Output: "成功.ofd"}, nil
			}
			return Result{}, errors.New("损坏文件")
		})
	if err != nil || calls != 300 || summary.Succeeded != 1 || summary.Failed != 299 ||
		summary.DetailCount != 299 || len(summary.Details) != 100 {
		t.Fatalf("流式汇总错误：%+v，调用 %d，%v", summary, calls, err)
	}
}

func TestStreamCancellationStopsDiscovery(t *testing.T) {
	root := t.TempDir()
	for i := range 300 {
		writeFile(t, filepath.Join(root, fmt.Sprintf("%04d.ofd", i)), "输入")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	summary, err := runStream(ctx, scan.Source{Path: root, Directory: true}, Request{}, nil,
		func(context.Context, Request) (Result, error) {
			calls++
			cancel()
			return Result{}, context.Canceled
		})
	if !errors.Is(err, context.Canceled) || calls != 1 || summary.Failed != 0 {
		t.Fatalf("取消后仍检索或错误地计入失败：%+v，调用 %d，%v", summary, calls, err)
	}
}

func TestStreamOutputRulesAndRelativePaths(t *testing.T) {
	root := t.TempDir()
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "nested", "deep")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "a.pdf"), "输入")
	output := filepath.Join(root, "exports")
	if err := os.Mkdir(output, 0755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(output, "generated.ofd"), "不应扫描")
	calls := 0
	run := func(_ context.Context, req Request) (Result, error) {
		calls++
		if req.RelativeDir != filepath.Join("nested", "deep") || req.OutputDir != output {
			t.Fatalf("未传递相对输出目录：%+v", req)
		}
		return Result{Output: "a.ofd"}, nil
	}
	summary, err := runStream(t.Context(), scan.Source{Path: root, Directory: true},
		Request{OutputDir: output}, nil, run)
	if err != nil || calls != 1 || summary.Succeeded != 1 {
		t.Fatalf("子输出目录未跳过：%+v，调用 %d，%v", summary, calls, err)
	}
	for _, dir := range []string{root, filepath.Dir(root)} {
		_, err := runStream(t.Context(), scan.Source{Path: root, Directory: true}, Request{OutputDir: dir}, nil, run)
		if err == nil {
			t.Fatalf("不应允许会重新扫描输出的目录：%s", dir)
		}
	}
}
