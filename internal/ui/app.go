// Package ui 实现原生桌面转换窗口，所有界面状态均由 UI 线程持有。
package ui

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/haiodo/gowt"
	"github.com/zc310/ofd-pdf-converter/internal/convert"
	"github.com/zc310/ofd-pdf-converter/internal/scan"
)

type item struct {
	source  scan.Source
	request convert.Request
	state   convert.State
	result  convert.Result
	err     error
	summary convert.StreamSummary
}

type window struct {
	app         *gowt.App
	w           *gowt.Window
	aboutWindow *gowt.Window
	items       []item
	pending     int
	job         *gowt.Job
	scanning    bool
	closing     bool
	canceling   bool
	updating    bool
	lossy       bool
	started     time.Time
	activity    string
	stream      convert.StreamProgress

	table        *gowt.TableView
	add          *gowt.ButtonView
	addDirectory *gowt.ButtonView
	remove       *gowt.ButtonView
	clear        *gowt.ButtonView
	start        *gowt.ButtonView
	cancel       *gowt.ButtonView
	open         *gowt.ButtonView
	directory    *gowt.TextView
	browse       *gowt.ButtonView
	options      *gowt.DisclosureView
	password     *gowt.TextView
	passwordFor  *gowt.LabelView
	details      *gowt.TextView
	status       *gowt.LabelView
	progress     *gowt.ProgressView
}

// Run 启动桌面界面。无图形环境或缺少原生运行库时返回启动错误。
func Run() error {
	gowt.SetAppName("OFD / PDF 转换器")
	return gowt.Run(func(app *gowt.App) {
		c := &window{app: app}
		c.build()
		app.OnOpenFiles(c.addFiles)
		c.w.Show()
	})
}

func (c *window) build() {
	c.w = c.app.Window("OFD / PDF 转换器", gowt.ID("main"), gowt.Padding(16), gowt.Gap(10))
	c.w.SetSize(1000, 720)
	c.w.SetMinSize(820, 640)
	c.w.Add(
		gowt.HBox(gowt.GrowX(),
			gowt.Label("OFD / PDF 转换器", gowt.Typeface(gowt.Type.Title)),
			gowt.Spacer(),
			c.button("关于", "info", gowt.ID("about"), gowt.OnClick(c.showAbout))),
		gowt.Label("添加文件或目录；目录只登记路径，开始后边检索子目录边转换，不展开文件列表。", gowt.Wrap(), gowt.GrowX()),
		gowt.HBox(gowt.GrowX(),
			c.button("添加文件", "add", gowt.ID("add"), gowt.Ref(&c.add), gowt.OnClick(c.chooseFiles)),
			c.button("添加目录", "folder", gowt.ID("add-directory"), gowt.Ref(&c.addDirectory), gowt.OnClick(c.chooseDirectory)),
			c.button("移除选中", "remove", gowt.ID("remove"), gowt.Ref(&c.remove), gowt.OnClick(c.removeSelected)),
			c.button("清空", "delete", gowt.ID("clear"), gowt.Ref(&c.clear), gowt.OnClick(func() {
				if c.job == nil {
					c.items = nil
					c.pending = 0
					c.table.Clear()
					c.status.SetText("请添加文件或目录，也可直接拖入列表。")
					c.progress.SetValue(0)
					c.refreshSelection()
				}
			}))),
		gowt.Table(gowt.ID("files"), gowt.Ref(&c.table), gowt.MultiSelect(), gowt.Grow(),
			gowt.Init(func(t *gowt.TableView) {
				t.Column("来源", 240)
				t.Column("转换方向", 110)
				t.Column("状态", 130)
				t.Column("结果 / 输出文件", 440)
			}),
			gowt.OnSelect(func(int) { c.refreshSelection() })),
		gowt.HBox(gowt.GrowX(),
			gowt.Label("输出目录", gowt.Place(gowt.AlignStart, gowt.AlignCenter)),
			gowt.Text(gowt.ID("directory"), gowt.Ref(&c.directory), gowt.GrowX(), gowt.Place(gowt.AlignFill, gowt.AlignCenter),
				gowt.Hint("留空：每个输入文件所在目录下的“转换结果”")),
			c.button("选择…", "folder", gowt.ID("browse"), gowt.Ref(&c.browse), gowt.Place(gowt.AlignStart, gowt.AlignCenter), gowt.OnClick(func() {
				if dir, ok := c.w.DirDialog("选择输出目录", c.directory.Text()); ok {
					c.directory.SetText(dir)
				}
			}))),
		gowt.Label("已有文件保留，重名自动追加序号。转换不保证完全无损，原数字签名不会随格式转换保留。",
			gowt.GrowX(), gowt.Wrap(), gowt.Typeface(gowt.Type.Caption)),
		gowt.Disclosure("高级设置", gowt.ID("options"), gowt.Ref(&c.options), gowt.Collapsed(), gowt.GrowX(),
			gowt.Button("OFD → PDF：有损压缩图片（可能降低画质）", gowt.ID("lossy"), gowt.Check(),
				gowt.OnChange(func(v bool) { c.lossy = v })),
			gowt.Label("单独添加的 PDF 可选中后设置打开密码；目录内的加密 PDF 会报告失败。密码仅保存在运行内存中。",
				gowt.Wrap(), gowt.GrowX()),
			gowt.HBox(gowt.GrowX(),
				gowt.Label("PDF 密码"),
				gowt.Text(gowt.ID("password"), gowt.Ref(&c.password), gowt.Password(), gowt.Size(220, 0),
					gowt.OnChange(func(s string) {
						if i := c.selectedPDF(); !c.updating && c.job == nil && i >= 0 {
							c.items[i].request.Password = s
						}
					})),
				gowt.Label("", gowt.Ref(&c.passwordFor), gowt.GrowX()))),
		gowt.HBox(gowt.GrowX(),
			gowt.Label("选中文件的路径、错误与转换提示"),
			gowt.Spacer(),
			c.button("打开输出目录", "open", gowt.ID("open"), gowt.Ref(&c.open), gowt.OnClick(c.openOutput))),
		gowt.Text(gowt.ID("details"), gowt.Ref(&c.details), gowt.Multiline(), gowt.ReadOnly(),
			gowt.GrowX(), gowt.Size(0, 105)),
		gowt.Progress(1, gowt.ID("progress"), gowt.Ref(&c.progress), gowt.GrowX(), gowt.Indeterminate()),
		gowt.HBox(gowt.GrowX(),
			gowt.Label("请添加文件或目录，也可直接拖入列表。", gowt.ID("status"), gowt.Ref(&c.status), gowt.GrowX()),
			c.button("开始转换", "play", gowt.ID("start"), gowt.Ref(&c.start), gowt.OnClick(c.startBatch)),
			c.button("取消", "stop", gowt.ID("cancel"), gowt.Ref(&c.cancel), gowt.OnClick(c.cancelBatch))))
	c.app.OnAbout(c.showAbout)
	gowt.DropOn(c.table, gowt.Drop{
		Files: func(paths []string, _ gowt.Op) { c.addFiles(paths) },
		Over:  func(int, int) bool { return c.job == nil },
	})
	c.w.OnClose(func() bool {
		if c.job == nil {
			if c.aboutWindow != nil {
				c.aboutWindow.Close()
			}
			return true
		}
		c.closing = true
		c.cancelBatch()
		c.status.SetText("正在停止任务并清理文件，完成后关闭窗口…")
		return false
	})
	c.refreshSelection()
}

func (c *window) chooseFiles() {
	c.addFiles(c.w.FileDialog(gowt.FileDialog{
		Title: "添加 OFD / PDF 文件", Multi: true,
		Filters: []gowt.FileFilter{{Name: "OFD / PDF 文件", Pattern: "*.ofd;*.pdf;*.OFD;*.PDF"}},
	}))
}

func (c *window) removeSelected() {
	if c.job != nil {
		return
	}
	selected := make(map[int]bool)
	for _, i := range c.table.Selected() {
		selected[i] = true
	}
	kept := c.items[:0]
	for i, it := range c.items {
		if selected[i] {
			if needsConversion(it.state) {
				c.pending--
			}
		} else {
			kept = append(kept, it)
		}
	}
	clear(c.items[len(kept):])
	c.items = kept
	c.rebuildRows()
	c.status.SetText(fmt.Sprintf("共 %d 个来源。", len(c.items)))
	c.refreshSelection()
}

func (c *window) selectedPDF() int {
	selected := c.table.Selected()
	if len(selected) != 1 {
		return -1
	}
	i := selected[0]
	if i < 0 || i >= len(c.items) || c.items[i].source.Directory {
		return -1
	}
	from, _, _ := convert.Direction(c.items[i].request.Input)
	if from != "pdf" {
		return -1
	}
	return i
}

func (c *window) refreshSelection() {
	idle := c.job == nil
	c.add.SetEnabled(idle)
	c.addDirectory.SetEnabled(idle)
	c.remove.SetEnabled(idle && len(c.table.Selected()) > 0)
	c.clear.SetEnabled(idle && len(c.items) > 0)
	c.directory.SetEnabled(idle)
	c.browse.SetEnabled(idle)
	c.options.SetEnabled(idle)
	c.start.SetEnabled(idle && c.pending > 0)
	c.cancel.SetEnabled(!idle && !c.canceling)
	c.cancel.SetText("取消")
	c.progress.SetVisible(!idle)
	if c.scanning {
		c.cancel.SetText("取消添加")
	}
	c.updating = true
	c.password.SetText("")
	c.password.SetEnabled(false)
	c.passwordFor.SetText("请选择一份 PDF")
	if i := c.selectedPDF(); i >= 0 {
		c.password.SetText(c.items[i].request.Password)
		c.password.SetEnabled(idle)
		c.passwordFor.SetText(filepath.Base(c.items[i].request.Input))
	}
	c.updating = false
	c.open.SetEnabled(false)
	details := ""
	if i := c.table.Index(); i >= 0 && i < len(c.items) {
		it := c.items[i]
		details = fmt.Sprintf("输入：%s\n状态：%s", it.request.Input, it.state)
		if it.request.RelativeDir != "" {
			details += "\n相对目录：" + it.request.RelativeDir
		}
		if it.source.Directory {
			details += fmt.Sprintf("\n目录流式处理：成功 %d · 有提示 %d · 失败 %d",
				it.summary.Succeeded, it.summary.Warned, it.summary.Failed)
			if it.summary.Input != "" {
				details += "\n最近文件：" + it.summary.Input
			}
			if it.summary.OutputDir != "" {
				details += "\n输出位置：" + it.summary.OutputDir
			}
			c.open.SetEnabled(it.summary.Succeeded+it.summary.Warned > 0)
		}
		if it.result.Output != "" {
			details += "\n输出：" + it.result.Output
			c.open.SetEnabled(true)
		}
		if it.err != nil {
			if it.state == convert.Canceled {
				details += "\n已取消；已经完成的结果保留。"
				if it.err != context.Canceled && it.err != context.DeadlineExceeded {
					details += "\n详情：" + it.err.Error()
				}
			} else {
				details += "\n错误：" + it.err.Error()
			}
		}
		for _, d := range it.result.Diagnostics {
			location := ""
			if d.Page > 0 {
				location = fmt.Sprintf("第 %d 页 ", d.Page)
			}
			details += fmt.Sprintf("\n提示：%s[%s] %s", location, d.Code, d.Message)
		}
		if extra := it.result.DiagnosticCount - len(it.result.Diagnostics); extra > 0 {
			details += fmt.Sprintf("\n另有 %d 条提示未展开。", extra)
		}
		if it.source.Directory {
			for _, detail := range it.summary.Details {
				details += "\n" + detail
			}
			if extra := it.summary.DetailCount - len(it.summary.Details); extra > 0 {
				details += fmt.Sprintf("\n另有 %d 条详情未展开。", extra)
			}
		}
	}
	c.details.SetText(details)
}

func (c *window) updateRow(i int) {
	it := c.items[i]
	row := c.table.RowAt(i)
	row.SetTextAt(2, string(it.state))
	if it.source.Directory {
		row.SetTextAt(3, fmt.Sprintf("成功 %d · 有提示 %d · 失败 %d", it.summary.Succeeded, it.summary.Warned, it.summary.Failed))
	} else {
		row.SetTextAt(3, it.result.Output)
	}
}

func needsConversion(state convert.State) bool {
	return state != convert.Succeeded && state != convert.Warned
}
func (c *window) cancelBatch() {
	if c.job == nil {
		return
	}
	c.canceling = true
	c.job.Cancel()
	c.cancel.SetEnabled(false)
	c.updateStatus()
}

func (c *window) updateStatus() {
	if c.job == nil || c.closing {
		return
	}
	activity := c.activity
	if c.scanning {
		if c.canceling {
			activity = "正在停止检索…"
		}
		c.status.SetText(fmt.Sprintf("%s · %s", elapsed(c.started), activity))
		return
	}
	if c.canceling {
		activity = "正在取消并清理文件…"
	}
	c.status.SetText(fmt.Sprintf("成功 %d · 有提示 %d · 失败 %d · %s · %s",
		c.stream.Succeeded, c.stream.Warned, c.stream.Failed, elapsed(c.started), activity))
}

func elapsed(start time.Time) string {
	return time.Since(start).Truncate(time.Second).String()
}

func (c *window) openOutput() {
	i := c.table.Index()
	if i < 0 || i >= len(c.items) {
		return
	}
	dir := filepath.Dir(c.items[i].result.Output)
	if c.items[i].source.Directory {
		dir = c.items[i].summary.OutputDir
	} else if c.items[i].result.Output == "" {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		c.message("无法打开目录", fmt.Sprintf("%s\n%v", dir, err))
		return
	}
	go func() { _ = cmd.Wait() }()
}

func (c *window) message(title, text string) {
	c.w.MessageBox(gowt.Message{Title: title, Text: text, Icon: gowt.IconWarning})
}
