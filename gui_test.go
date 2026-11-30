package main_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/haiodo/gowt/qa"
	"github.com/haiodo/gowt/qa/qatest"
	"github.com/zc310/ofd/pkg/creator"
)

func TestMain(m *testing.M) {
	if os.Getenv("OFD_GUI_TEST") != "1" {
		os.Exit(m.Run())
	}
	binary := os.Getenv("OFD_GUI_APP")
	if binary == "" {
		fmt.Fprintln(os.Stderr, "请先构建 -tags gowtqa 的程序，并通过 OFD_GUI_APP 指定路径")
		os.Exit(1)
	}
	qatest.RestartPerTest = true
	qatest.Main(m, binary)
}

func guiApp(t *testing.T) *qatest.Client {
	t.Helper()
	if os.Getenv("OFD_GUI_TEST") != "1" {
		t.Skip("设置 OFD_GUI_TEST=1 并提供桌面显示环境后运行")
	}
	return qatest.App(t)
}

func sampleOFD(t *testing.T, dir string) string {
	t.Helper()
	data, err := creator.Marshal(creator.Document{
		ID: "gui-test", Title: "界面转换测试", PageSize: creator.A4,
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

// 通过原生窗口执行添加、去重、双向转换及已有文件保护。
func TestGUIBatchRoundTrip(t *testing.T) {
	app := guiApp(t)
	dir := t.TempDir()
	input := sampleOFD(t, dir)
	rows := app.Find(qa.Class("TableItem").In(qa.ID("files")))
	if app.Find(qa.ID("start")).Node().Enabled {
		t.Fatal("空列表不应允许转换")
	}
	app.Answer(qa.Dialog{Kind: "file", Reply: []string{input, input}})
	app.Find(qa.ID("add")).Click()
	if len(rows.Nodes()) != 1 {
		t.Fatalf("重复文件未去重：%+v", rows.Nodes())
	}
	app.Find(qa.ID("start")).Click()
	outDir := filepath.Join(dir, "转换结果")
	pdf := filepath.Join(outDir, "示例.pdf")
	data, err := os.ReadFile(pdf)
	if err != nil || !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("界面转换未生成 PDF：%v", err)
	}
	if got := app.Find(qa.ID("status")).Node().Text; !strings.Contains(got, "成功 1") {
		t.Fatalf("完成状态：%s", got)
	}
	// 将同名原文件放在输出目录，PDF 转 OFD 必须自动编号。
	existing := filepath.Join(outDir, "示例.ofd")
	if err := os.WriteFile(existing, []byte("已有文件"), 0600); err != nil {
		t.Fatal(err)
	}
	app.Answer(qa.Dialog{Kind: "file", Reply: []string{pdf}})
	app.Find(qa.ID("add")).Click()
	app.Find(qa.ID("directory")).Type(outDir)
	app.Find(qa.ID("start")).Click()
	if _, err := os.Stat(filepath.Join(outDir, "示例 (1).ofd")); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(existing)
	if err != nil || string(data) != "已有文件" {
		t.Fatal("已有输出被覆盖")
	}
	if got := app.Find(qa.ID("status")).Node().Text; !strings.Contains(got, "成功 2") {
		t.Fatalf("完成状态：%s", got)
	}
	if !app.Find(qa.ID("open")).Node().Enabled {
		t.Fatal("成功后应可以打开输出目录")
	}
	t.Log("界面截图：", app.Shot("batch-completed"))
}

func TestGUIFailureContinuesAndSelectionRemoves(t *testing.T) {
	app := guiApp(t)
	dir := t.TempDir()
	input := sampleOFD(t, dir)
	bad := filepath.Join(dir, "损坏.pdf")
	if err := os.WriteFile(bad, []byte("这不是 PDF"), 0600); err != nil {
		t.Fatal(err)
	}
	app.Answer(qa.Dialog{Kind: "file", Reply: []string{bad, input}})
	app.Find(qa.ID("add")).Click()
	app.Find(qa.ID("start")).Click()
	if got := app.Find(qa.ID("status")).Node().Text; !strings.Contains(got, "失败 1") || !strings.Contains(got, "成功 1") {
		t.Fatalf("失败后未继续处理：%s", got)
	}
	app.Find(qa.ID("files")).Select(0)
	if got := app.Find(qa.ID("details")).Node().Value; !strings.Contains(got, "错误：") {
		t.Fatalf("缺少失败详情：%s", got)
	}
	app.Find(qa.ID("remove")).Click()
	if len(app.Find(qa.Class("TableItem").In(qa.ID("files"))).Nodes()) != 1 {
		t.Fatal("未移除选中的任务")
	}
	app.Find(qa.ID("clear")).Click()
	if app.Find(qa.ID("start")).Node().Enabled {
		t.Fatal("清空列表后仍可开始转换")
	}
}

func TestGUIAddDirectoryRecursively(t *testing.T) {
	app := guiApp(t)
	root := t.TempDir()
	input := sampleOFD(t, root)
	nested := filepath.Join(root, "子目录", "更深目录")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}
	sampleOFD(t, nested)
	// 这些文件不应出现在队列中：其他格式、默认输出和自定义输出。
	output := filepath.Join(root, "统一输出")
	for _, name := range []string{"notes.txt", "转换结果/old.pdf", "子目录/转换结果/old.ofd", "统一输出/old.pdf"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("不应检索"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	app.Find(qa.ID("directory")).Type(output)
	app.Answer(qa.Dialog{Kind: "file", Reply: []string{input}})
	app.Find(qa.ID("add")).Click()
	app.Answer(qa.Dialog{Kind: "dir", Reply: root})
	app.Find(qa.ID("add-directory")).Click()
	rows := app.Find(qa.Class("TableItem").In(qa.ID("files")))
	if got := len(rows.Nodes()); got != 1 {
		t.Fatalf("目录不应展开，且应覆盖已添加的子文件：队列有 %d 个来源", got)
	}
	app.Answer(qa.Dialog{Kind: "dir", Reply: root})
	app.Find(qa.ID("add-directory")).Click()
	if len(rows.Nodes()) != 1 {
		t.Fatal("重复选择目录不应添加重复来源")
	}
	if !app.Find(qa.ID("add-directory")).Node().Enabled {
		t.Fatal("检索结束后应恢复目录添加按钮")
	}
	// 添加目录后才创建的新文件也应在开始转换时发现。
	later := filepath.Join(root, "稍后添加")
	if err := os.Mkdir(later, 0755); err != nil {
		t.Fatal(err)
	}
	sampleOFD(t, later)
	app.Find(qa.ID("start")).Click()
	if got := app.Find(qa.ID("status")).Node().Text; !strings.Contains(got, "成功 3") {
		t.Fatalf("目录检索后的批量转换失败：%s", got)
	}
	for _, name := range []string{"示例.pdf", filepath.Join("子目录", "更深目录", "示例.pdf"), filepath.Join("稍后添加", "示例.pdf")} {
		data, err := os.ReadFile(filepath.Join(output, name))
		if err != nil || !strings.HasPrefix(string(data), "%PDF-") {
			t.Fatalf("未按原目录结构生成结果 %s：%v", name, err)
		}
	}
	t.Log("目录检索截图：", app.Shot("directory-converted"))
}

func TestGUIStreamDirectoryCanCancel(t *testing.T) {
	app := guiApp(t)
	root := t.TempDir()
	for i := range 10000 {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("%05d.pdf", i)), []byte("损坏 PDF"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	app.Answer(qa.Dialog{Kind: "dir", Reply: root})
	app.Find(qa.ID("add-directory")).Click()
	if len(app.Find(qa.Class("TableItem").In(qa.ID("files"))).Nodes()) != 1 {
		t.Fatal("一万个文件不应展开为一万行")
	}
	if _, err := app.Call("act", map[string]any{
		"selector": qa.ID("start"), "action": "click", "settle": false,
	}); err != nil {
		t.Fatal(err)
	}
	app.Find(qa.ID("cancel")).Click()
	if got := app.Find(qa.ID("status")).Node().Text; !strings.Contains(got, "已取消") {
		t.Fatalf("流式任务未正确取消：%s", got)
	}
	if !app.Find(qa.ID("add-directory")).Node().Enabled {
		t.Fatal("取消后界面未恢复")
	}
	partials, err := filepath.Glob(filepath.Join(root, "转换结果", ".ofd-pdf-*"))
	if err != nil || len(partials) != 0 {
		t.Fatalf("取消后残留临时输出：%v，%v", partials, err)
	}
}

func TestGUIAbout(t *testing.T) {
	if os.Getenv("OFD_GUI_TEST") != "1" {
		t.Skip("设置 OFD_GUI_TEST=1 并提供桌面显示环境后运行")
	}
	var opened string
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		// 用临时启动器记录参数，验证项目链接而不启动真实浏览器或访问网络。
		dir := t.TempDir()
		name := "xdg-open"
		if runtime.GOOS == "darwin" {
			name = "open"
		}
		opened = filepath.Join(dir, "opened-url")
		script := "#!/bin/sh\nprintf '%s\\n' \"$1\" > \"$OFD_TEST_OPEN_LOG\"\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("OFD_TEST_OPEN_LOG", opened)
	}
	app := guiApp(t)
	app.Find(qa.ID("about")).Click()
	panel := app.Find(qa.ID("about-window"))
	if !panel.Node().Visible {
		t.Fatal("关于窗口未显示")
	}
	if panel.Node().Class != "Shell" {
		t.Fatal("关于应使用普通窗口")
	}
	// 切换到主窗口后仍保留关于窗口，避免重新引入失焦自动关闭的浮层。
	app.Find(qa.ID("add")).Focus()
	if !panel.Node().Visible {
		t.Fatal("切换焦点后关于窗口消失")
	}
	app.Find(qa.ID("about")).Click()
	if len(panel.Nodes()) != 1 {
		t.Fatal("重复点击关于不应创建多个窗口")
	}
	if got := app.Find(qa.ID("project-link")).Node().Text; !strings.Contains(got, "https://github.com/zc310/ofd-pdf-converter") {
		t.Fatalf("项目地址不正确：%s", got)
	}
	t.Log("关于窗口截图：", app.ShotOf("about", qa.ID("about-window")))
	if opened != "" {
		app.Find(qa.ID("project-link")).Click()
		app.Eventually(3*time.Second, func() (any, bool) {
			data, err := os.ReadFile(opened)
			return string(data), err == nil && strings.TrimSpace(string(data)) == "https://github.com/zc310/ofd-pdf-converter"
		})
	}
	app.Find(qa.ID("about-close")).Click()
	if panel.Exists() {
		t.Fatal("关于窗口未关闭")
	}
	app.Find(qa.ID("about")).Click()
	if len(panel.Nodes()) != 1 {
		t.Fatal("关于窗口未正确重新打开")
	}
	app.Find(qa.ID("about-close")).Key("Esc")
	if panel.Exists() {
		t.Fatal("Esc 未关闭关于窗口")
	}
	if !app.Find(qa.ID("main")).Exists() {
		t.Fatal("关闭关于窗口不应关闭主窗口")
	}
}

// 原生 X11 鼠标点击经过 GTK 的焦点和鼠标事件，补足 QA 语义点击的覆盖范围。
func TestGUIAboutNativeX11(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("OFD_NATIVE_X11_TEST") != "1" {
		t.Skip("仅在独立 X11 测试显示中设置 OFD_NATIVE_X11_TEST=1 后运行")
	}
	app := guiApp(t)
	click := func(id string) {
		t.Helper()
		bounds := app.Find(qa.ID(id)).Node().Bounds
		cmd := exec.Command("python3", "testdata/x11_click.py", "OFD / PDF 转换器",
			strconv.Itoa(bounds[0]+bounds[2]/2), strconv.Itoa(bounds[1]+bounds[3]/2))
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("原生 X11 点击：%v\n%s", err, output)
		}
	}
	click("about")
	app.Eventually(3*time.Second, func() (any, bool) {
		nodes := app.Find(qa.ID("about-window")).Nodes()
		return nodes, len(nodes) == 1 && nodes[0].Visible
	})
	// 点击主窗口的添加按钮会真实切换焦点；文件选择取消后关于窗口应保留。
	app.Answer(qa.Dialog{Kind: "file", Cancel: true})
	click("add")
	app.Settle()
	if !app.Find(qa.ID("about-window")).Node().Visible {
		t.Fatal("主窗口重新获得焦点后关于窗口消失")
	}
	click("about")
	app.Settle()
	if len(app.Find(qa.ID("about-window")).Nodes()) != 1 {
		t.Fatal("再次点击关于创建了重复窗口")
	}
	t.Log("原生点击后的关于窗口：", app.ShotOf("about-native", qa.ID("about-window")))
	app.Find(qa.ID("about-close")).Click()
}
