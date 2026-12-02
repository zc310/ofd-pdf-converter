package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/ncruces/zenity"
	"github.com/zc310/ofd-pdf-converter/internal/convert"
	"github.com/zc310/ofd/pkg/creator"
)

type uiHarness struct {
	c      *window
	view   *mui.Tester
	events chan func()
}

// 模拟串行事件循环，后台调度必须等到该循环执行后才返回，竞态检查同样适用。
func newHarness(t *testing.T) *uiHarness {
	t.Helper()
	h := &uiHarness{c: newWindow(), events: make(chan func())}
	h.view = mui.NewTester(h.c.view, 900, 640)
	h.c.dispatch = func(fn func()) {
		done := make(chan struct{})
		h.events <- func() { fn(); close(done) }
		<-done
	}
	t.Cleanup(func() {
		if h.c.job != nil {
			h.c.cancelBatch()
			h.wait(t)
		}
		h.c.close()
	})
	return h
}

func (h *uiHarness) wait(t *testing.T) {
	t.Helper()
	timeout := time.NewTimer(20 * time.Second)
	defer timeout.Stop()
	for h.c.job != nil {
		select {
		case fn := <-h.events:
			fn()
			h.view.Frame()
		case <-timeout.C:
			t.Fatal("界面后台任务未完成")
		}
	}
}

func (h *uiHarness) click(t *testing.T, label string) {
	t.Helper()
	h.view.Frame()
	if err := h.view.Click(label); err != nil {
		t.Fatal(err)
	}
}

func (h *uiHarness) disabled(label string) bool {
	h.view.Frame()
	info, ok := h.view.AccessByRole(mui.RoleButton, label)
	return !ok || info.Disabled
}

func sampleOFD(t *testing.T, dir string) string {
	t.Helper()
	data, err := creator.Marshal(creator.Document{
		ID: "mygo-test", Title: "界面转换测试", PageSize: creator.A4,
		Pages: []creator.Page{{Items: []creator.Item{
			creator.Path{X: 20, Y: 20, Width: 80, Height: 40,
				Data: "M 0 0 L 80 0 L 80 40 L 0 40 C", Fill: true,
				FillColor: &creator.Color{R: 40, G: 120, B: 200}},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "示例.ofd")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// 用真实转换引擎验证 MyGo 按钮、任务状态及双向转换的重名保护。
func TestBatchRoundTrip(t *testing.T) {
	h := newHarness(t)
	c := h.c
	if !h.disabled("开始转换") {
		t.Fatal("空列表不应允许开始")
	}
	dir := t.TempDir()
	input := sampleOFD(t, dir)
	c.addFiles([]string{input, input})
	h.wait(t)
	if len(c.items) != 1 || h.disabled("开始转换") {
		t.Fatal("来源未去重或未恢复开始按钮")
	}
	h.click(t, "开始转换")
	if !h.disabled("添加文件") || h.disabled("取消") {
		t.Fatal("转换期间控件状态不正确")
	}
	h.wait(t)
	pdf := filepath.Join(dir, "转换结果", "示例.pdf")
	data, err := os.ReadFile(pdf)
	if err != nil || !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("未生成 PDF：%v", err)
	}
	existing := filepath.Join(dir, "转换结果", "示例.ofd")
	if err := os.WriteFile(existing, []byte("已有文件"), 0600); err != nil {
		t.Fatal(err)
	}
	c.addFiles([]string{pdf})
	h.wait(t)
	c.directory = filepath.Dir(pdf)
	h.click(t, "开始转换")
	h.wait(t)
	if _, err := os.Stat(filepath.Join(filepath.Dir(pdf), "示例 (1).ofd")); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(existing)
	if err != nil || string(data) != "已有文件" {
		t.Fatal("原文件被改写")
	}
	if !strings.Contains(c.status, "成功 2") || h.disabled("打开输出目录") || c.job != nil {
		t.Fatalf("完成状态不正确：%s", c.status)
	}
}

func TestFailureSelectionAndPasswords(t *testing.T) {
	h := newHarness(t)
	c := h.c
	dir := t.TempDir()
	good := sampleOFD(t, dir)
	bad := filepath.Join(dir, "损坏.pdf")
	if err := os.WriteFile(bad, []byte("损坏"), 0600); err != nil {
		t.Fatal(err)
	}
	c.addFiles([]string{bad, good})
	h.wait(t)
	pdfIndex := 0
	if c.items[0].request.Input != bad {
		pdfIndex = 1
	}
	c.selectOnly(pdfIndex)
	h.click(t, "高级设置")
	h.click(t, "PDF 打开密码")
	h.view.Type("secret")
	if c.items[pdfIndex].request.Password != "secret" {
		t.Fatal("密码未关联到选中 PDF")
	}
	h.click(t, "开始转换")
	h.wait(t)
	if !strings.Contains(c.status, "失败 1") || !strings.Contains(c.status, "成功 1") {
		t.Fatalf("失败后未继续：%s", c.status)
	}
	c.selectOnly(pdfIndex)
	if !strings.Contains(c.details, "错误：") {
		t.Fatal("缺少错误详情")
	}
	c.selected = map[int]bool{0: true, 1: true}
	c.refreshSelection()
	h.click(t, "移除选中")
	if len(c.items) != 0 || c.pending != 0 || !h.disabled("开始转换") {
		t.Fatal("多选移除后队列状态错误")
	}
}

func TestDirectoryStreamingAndRelativePaths(t *testing.T) {
	h := newHarness(t)
	c := h.c
	root := t.TempDir()
	first := sampleOFD(t, root)
	c.addFiles([]string{first})
	h.wait(t)
	c.addFiles([]string{root, root})
	h.wait(t)
	if len(c.items) != 1 || !c.items[0].source.Directory {
		t.Fatal("目录应覆盖已有单文件，且不展开、不重复")
	}
	nested := filepath.Join(root, "子目录", "开始前新增")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	sampleOFD(t, nested)
	output := filepath.Join(root, "统一输出")
	if err := os.Mkdir(output, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(output, "跳过.pdf"), []byte("不应检索"), 0600); err != nil {
		t.Fatal(err)
	}
	c.directory = output
	h.click(t, "开始转换")
	h.wait(t)
	if !strings.Contains(c.status, "成功 2") || len(c.items) != 1 {
		t.Fatalf("目录汇总错误：%s", c.status)
	}
	if _, err := os.Stat(filepath.Join(output, "子目录", "开始前新增", "示例.pdf")); err != nil {
		t.Fatal("未保留相对目录：", err)
	}
}

func TestCancelDirectoryAndCloseWaitForCleanup(t *testing.T) {
	h := newHarness(t)
	c := h.c
	root := t.TempDir()
	for i := range 1000 {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("%04d.pdf", i)), []byte("损坏"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c.addFiles([]string{root})
	h.wait(t)
	if len(c.items) != 1 {
		t.Fatal("目录中的文件不应展开为任务行")
	}
	h.click(t, "开始转换")
	h.click(t, "取消")
	h.wait(t)
	if !strings.Contains(c.status, "已取消") || h.disabled("添加文件") {
		t.Fatal("取消后未恢复界面")
	}
	partials, err := filepath.Glob(filepath.Join(root, "转换结果", ".ofd-pdf-*"))
	if err != nil || len(partials) != 0 {
		t.Fatalf("取消残留文件：%v %v", partials, err)
	}
	cleaned := make(chan struct{})
	c.runTask(func(ctx context.Context) error {
		<-ctx.Done()
		close(cleaned)
		return ctx.Err()
	}, nil, func(error) {
		select {
		case <-cleaned:
		default:
			t.Error("任务清理前关闭了窗口")
		}
		c.close()
	})
	c.requestClose()
	if !c.closing || c.job == nil {
		t.Fatal("窗口关闭时没有等待取消")
	}
	h.wait(t)
	if !c.closed {
		t.Fatal("任务结束后窗口未关闭")
	}
}

func TestAboutWindowAndEscape(t *testing.T) {
	originalVersion := Version
	Version = "v1.2.3-rc.1"
	t.Cleanup(func() { Version = originalVersion })
	closed := false
	tt := mui.NewTester(func(ctx *mui.Context) {
		aboutView(ctx, func() { closed = true })
	}, aboutWidth, aboutHeight)
	if !tt.HasText(projectURL) || !strings.Contains(strings.Join(tt.Texts(), "\n"), "MyGo") {
		t.Fatal("关于窗口缺少项目链接或框架信息")
	}
	if !tt.HasText("版本：v1.2.3-rc.1") {
		t.Fatal("关于窗口未显示发行版本")
	}
	if bounds, ok := tt.Find("关闭"); !ok || bounds.X < aboutWidth-160 || bounds.Y < aboutHeight-80 ||
		bounds.X+bounds.W > aboutWidth-24 || bounds.Y+bounds.H > aboutHeight-24 {
		t.Fatalf("关闭按钮未放在窗口右下角或超出内边距：%+v", bounds)
	}
	for _, link := range []struct{ label, url string }{
		{projectURL, projectURL}, {"zc310/ofd", engineURL}, {"MyGo", mygoURL},
	} {
		if err := tt.Click(link.label); err != nil {
			t.Fatalf("点击项目链接 %s：%v", link.label, err)
		}
		opened := tt.OpenedURLs()
		if len(opened) == 0 || opened[len(opened)-1] != link.url {
			t.Fatalf("项目链接 %s 打开地址错误：%v", link.label, opened)
		}
	}
	tt.Key(0, mui.KeyEscape)
	if !closed {
		t.Fatal("Esc 未关闭关于窗口")
	}
	closed = false
	if err := tt.Click("关闭"); err != nil || !closed {
		t.Fatal("关闭按钮未生效：", err)
	}
}

type fakeChooser struct {
	selected []string
	dir      string
	err      error
}

func (f fakeChooser) files(context.Context, ...zenity.Option) ([]string, error) {
	return f.selected, f.err
}

func (f fakeChooser) folder(context.Context, ...zenity.Option) (string, error) {
	return f.dir, f.err
}

func TestNativeFileAndFolderSelection(t *testing.T) {
	h := newHarness(t)
	root := t.TempDir()
	first := sampleOFD(t, root)
	second := filepath.Join(root, "另一份.PdF")
	if err := os.WriteFile(second, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	h.c.chooser = fakeChooser{selected: []string{first, second, first}, dir: root}
	h.click(t, "添加文件")
	h.wait(t)
	if len(h.c.items) != 2 || h.c.items[0].state != convert.Waiting {
		t.Fatal("未批量添加所选文件")
	}
	h.click(t, "添加目录")
	h.wait(t)
	if len(h.c.items) != 1 || !h.c.items[0].source.Directory {
		t.Fatal("目录选择没有合并被覆盖的文件")
	}
	h.click(t, "选择…")
	h.wait(t)
	if h.c.directory != root {
		t.Fatal("输出目录未更新")
	}
	h.c.chooser = fakeChooser{err: zenity.ErrCanceled}
	h.click(t, "添加文件")
	h.wait(t)
	if len(h.c.items) != 1 || h.disabled("添加文件") || !strings.Contains(h.c.status, "已取消选择") {
		t.Fatal("取消文件选择后状态不正确")
	}
}

// 验证真实表格点击和复选框不会互相覆盖多选，并覆盖清空后的输入状态。
func TestTableSelectionAndClear(t *testing.T) {
	h := newHarness(t)
	root := t.TempDir()
	first := sampleOFD(t, root)
	second := filepath.Join(root, "第二份.pdf")
	if err := os.WriteFile(second, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	h.c.addFiles([]string{first, second})
	h.wait(t)
	// 点选行首文件名的文本位置，避开复选框。
	h.view.Frame()
	rect, ok := h.view.Find(filepath.Base(first))
	if !ok {
		t.Fatal("表格未显示输入文件")
	}
	h.view.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	if h.c.focused != 0 || !h.c.selected[0] {
		t.Fatalf("点击表格未选择行：%v %v", h.c.focused, h.c.selected)
	}
	h.click(t, "勾选 "+filepath.Base(second))
	if !h.c.selected[0] || !h.c.selected[1] || h.c.selectedPDF() != -1 {
		t.Fatalf("复选框未保留多选：%v", h.c.selected)
	}
	h.click(t, "移除选中")
	if len(h.c.items) != 0 || h.c.focused != -1 || h.c.password != "" {
		t.Fatal("移除后残留选择或密码")
	}
	h.c.addFiles([]string{first})
	h.wait(t)
	h.click(t, "清空")
	if len(h.c.items) != 0 || h.c.pending != 0 || !h.disabled("开始转换") {
		t.Fatal("清空后仍有可转换任务")
	}
}
