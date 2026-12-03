package scan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func file(t testing.TB, root, name string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("内容"), 0600); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func TestResolveDoesNotExpandDirectory(t *testing.T) {
	root := t.TempDir()
	file(t, root, "a.pdf")
	file(t, root, "nested/b.ofd")
	sources, issues, err := Resolve(t.Context(), []string{root, filepath.Join(root, "missing")})
	if err != nil || len(sources) != 1 || !sources[0].Directory || len(issues) != 1 {
		t.Fatalf("添加目录只能登记一个来源：%+v，%v，%v", sources, issues, err)
	}
	if !Covered(sources[0], Source{Path: filepath.Join(sources[0].Path, "nested", "b.ofd")}) ||
		Covered(sources[0], Source{Path: sources[0].Path + "-other"}) {
		t.Fatal("来源重叠判断错误")
	}
}

func TestWalkPreservesStructureAndSkipsOutputs(t *testing.T) {
	root := t.TempDir()
	a := file(t, root, "a.PDF")
	b := file(t, root, "nested/deep/b.oFd")
	file(t, root, "notes.txt")
	file(t, root, "转换结果/old.pdf")
	file(t, root, "nested/转换结果/old.ofd")
	file(t, root, "Conversion Results/old.pdf")
	file(t, root, "nested/Conversion Results/old.ofd")
	output := filepath.Join(root, "exports")
	file(t, output, "old.ofd")
	got := map[string]string{}
	err := Walk(t.Context(), root, output, func(f File) error {
		got[f.Path] = f.RelativeDir
		return nil
	}, func(i Issue) { t.Errorf("不应出现检索错误：%v", i) })
	if err != nil || len(got) != 2 || got[a] != "" || got[b] != filepath.Join("nested", "deep") {
		t.Fatalf("流式检索结果错误：%v，%v", got, err)
	}
}

func TestWalkCancellationAndCallbackFailure(t *testing.T) {
	root := t.TempDir()
	for i := range 300 {
		file(t, root, fmt.Sprintf("%04d.pdf", i))
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	count := 0
	err := Walk(ctx, root, "", func(File) error {
		count++
		cancel()
		return nil
	}, nil)
	if !errors.Is(err, context.Canceled) || count != 1 {
		t.Fatalf("取消后仍继续读取：%d，%v", count, err)
	}
	failure := errors.New("调用方停止")
	if err := Walk(t.Context(), root, "", func(File) error { return failure }, nil); !errors.Is(err, failure) {
		t.Fatalf("未保留回调错误：%v", err)
	}
}

func TestWalkDoesNotFollowInternalSymlinks(t *testing.T) {
	root := t.TempDir()
	want := file(t, root, "source.pdf")
	if err := os.Symlink(root, filepath.Join(root, "loop")); err != nil {
		t.Skipf("环境无法创建符号链接：%v", err)
	}
	count := 0
	if err := Walk(t.Context(), root, "", func(f File) error {
		count++
		if f.Path != want {
			t.Errorf("访问了不应访问的文件：%s", f.Path)
		}
		return nil
	}, nil); err != nil || count != 1 {
		t.Fatalf("符号链接未跳过：%d，%v", count, err)
	}
}

func BenchmarkWalk50000(b *testing.B) {
	root := b.TempDir()
	for i := range 50000 {
		file(b, root, fmt.Sprintf("%05d.pdf", i))
	}
	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		count := 0
		if err := Walk(b.Context(), root, "", func(File) error { count++; return nil }, nil); err != nil || count != 50000 {
			b.Fatalf("批量检索失败：%d，%v", count, err)
		}
	}
}
