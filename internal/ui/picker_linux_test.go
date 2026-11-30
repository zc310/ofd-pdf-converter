package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ncruces/zenity"
)

// 通过临时 zenity 命令验证真实 Go 适配层的多选参数、过滤器及取消状态。
// 不打开系统对话框，不依赖测试机预装 zenity。
func TestZenityCommandIntegration(t *testing.T) {
	root := t.TempDir()
	log := filepath.Join(root, "arguments")
	reply := filepath.Join(root, "reply")
	t.Setenv("PATH", root)
	t.Setenv("OFD_ZENITY_ARGS", log)
	t.Setenv("OFD_ZENITY_REPLY", reply)
	first := sampleOFD(t, root)
	second := filepath.Join(root, "文件 带空格.PdF")
	if err := os.WriteFile(second, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	// 使用对话框请求的实际分隔符构造返回值，保留路径中的空格和中文。
	script := `#!/bin/sh
printf '%s\n' "$@" > "$OFD_ZENITY_ARGS"
if [ "$OFD_ZENITY_CANCEL" = 1 ]; then exit 1; fi
sep=''
while [ "$#" -gt 0 ]; do
  if [ "$1" = '--separator' ]; then shift; sep="$1"; fi
  shift
done
if [ -n "$sep" ]; then
  printf '%s%s%s\n' "$OFD_ZENITY_FIRST" "$sep" "$OFD_ZENITY_SECOND"
else
  /bin/cat "$OFD_ZENITY_REPLY"
fi
`
	if err := os.WriteFile(filepath.Join(root, "zenity"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OFD_ZENITY_FIRST", first)
	t.Setenv("OFD_ZENITY_SECOND", second)
	h := newHarness(t)
	h.click(t, "添加文件")
	h.wait(t)
	if len(h.c.items) != 2 {
		t.Fatal("zenity 多选结果没有完整加入队列")
	}
	args, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--file-selection", "--multiple", "--modal", "--file-filter=OFD / PDF 文件"} {
		if !strings.Contains(string(args), flag) {
			t.Fatalf("缺少对话框选项 %q：%s", flag, args)
		}
	}
	if err := os.WriteFile(reply, []byte(root+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h.click(t, "选择…")
	h.wait(t)
	args, _ = os.ReadFile(log)
	if h.c.directory != root || !strings.Contains(string(args), "--directory") {
		t.Fatal("zenity 目录选择没有正确更新输出目录")
	}
	t.Setenv("OFD_ZENITY_CANCEL", "1")
	h.click(t, "添加文件")
	h.wait(t)
	if !strings.Contains(h.c.status, "已取消选择") {
		t.Fatal("取消 zenity 应正常返回界面")
	}
}

type cancelChooser struct {
	fakeChooser
}

func (cancelChooser) files(ctx context.Context, _ ...zenity.Option) ([]string, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestCloseCancelsNativeDialog(t *testing.T) {
	h := newHarness(t)
	h.c.chooser = cancelChooser{}
	h.click(t, "添加文件")
	h.c.requestClose()
	if !h.c.closing || h.c.closed {
		t.Fatal("对话框退出前不应关闭主窗口")
	}
	h.wait(t)
	if !h.c.closed {
		t.Fatal("对话框取消后没有关闭主窗口")
	}
}
