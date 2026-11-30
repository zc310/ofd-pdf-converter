// Package ui 实现 MyGo 原生桌面窗口，界面状态由主线程持有。
package ui

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"
	"github.com/zc310/ofd-pdf-converter/assets"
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
	w, aboutWindow *mygo.Window
	items          []item
	selected       map[int]bool
	focused        int
	pending        int
	job            *task
	scanning       bool
	closing        bool
	closed         bool
	canceling      bool
	started        time.Time
	activity       string
	stream         convert.StreamProgress
	dispatch       func(func())
	chooser        fileChooser
	list           mui.ListState
	directory      string
	lossy          bool
	password       string
	passwordFor    string
	details        string
	status         string
	canOpen        bool
	advanced       bool
	messageOpen    bool
	messageTitle   string
	messageText    string
}

// Run 启动 MyGo 原生界面，不创建 WebView。
func Run() error {
	mygo.App.SetName("OFD / PDF 转换器")
	mygo.App.WhenReady(func() {
		c := newWindow()
		c.w = mygo.NewWindow(mygo.WindowOptions{
			Title: "OFD / PDF 转换器", Width: 900, Height: 640,
			MinWidth: 800, MinHeight: 600, Content: mui.View(c.view),
		})
		c.dispatch = func(fn func()) {
			mygo.RunOnMain(func() {
				fn()
				if !c.closed {
					c.w.Invalidate()
				}
			})
		}
		if err := c.w.SetIcon(assets.IconPNG); err != nil {
			c.message("无法设置窗口图标", err.Error())
		}
		c.w.OnClose(func(e *mygo.CloseEvent) {
			if !c.closed {
				e.PreventDefault()
				c.requestClose()
			}
		})
		c.w.OnFileDrop(func(e *mygo.FileDropEvent) {
			c.addFiles(e.Paths)
			c.w.Invalidate()
		})
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if c.job != nil {
				e.PreventDefault()
				c.requestClose()
			}
		})
		c.addFiles(os.Args[1:])
	})
	return mygo.App.Run()
}

func newWindow() *window {
	c := &window{
		selected: make(map[int]bool), focused: -1, chooser: nativeChooser{},
		status: "请添加文件或目录，也可直接拖入窗口。",
	}
	c.refreshSelection()
	return c
}

func (c *window) close() {
	if c.closed {
		return
	}
	c.closed = true
	if c.aboutWindow != nil {
		c.aboutWindow.Close()
	}
	if c.w != nil {
		c.w.Destroy()
		mygo.App.Quit()
	}
}

func (c *window) requestClose() {
	if c.job != nil {
		c.closing = true
		c.cancelBatch()
		c.status = "正在停止任务并清理文件，完成后关闭窗口…"
		return
	}
	c.close()
}

func (c *window) selectOnly(index int) {
	c.selected, c.focused = make(map[int]bool), -1
	if index >= 0 && index < len(c.items) {
		c.selected[index], c.focused = true, index
	}
	c.refreshSelection()
}

func (c *window) clearItems() {
	if c.job != nil {
		return
	}
	c.items, c.pending = nil, 0
	c.rebuildRows()
	c.status = "请添加文件或目录，也可直接拖入窗口。"
	c.refreshSelection()
}

func (c *window) removeSelected() {
	if c.job != nil {
		return
	}
	kept := c.items[:0]
	for i, it := range c.items {
		if c.selected[i] {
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
	c.status = fmt.Sprintf("共 %d 个来源。", len(c.items))
	c.refreshSelection()
}

func (c *window) selectedPDF() int {
	if len(c.selected) != 1 {
		return -1
	}
	i := -1
	for index := range c.selected {
		i = index
	}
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
	c.password, c.passwordFor = "", "请选择一份 PDF"
	if i := c.selectedPDF(); i >= 0 {
		c.password = c.items[i].request.Password
		c.passwordFor = c.rowText(i, 0)
	}
	c.canOpen = false
	details := ""
	if i := c.focused; i >= 0 && i < len(c.items) {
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
			c.canOpen = it.summary.Succeeded+it.summary.Warned > 0
		}
		if it.result.Output != "" {
			details += "\n输出：" + it.result.Output
			c.canOpen = true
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
	c.details = details
}

func needsConversion(state convert.State) bool {
	return state != convert.Succeeded && state != convert.Warned
}

func (c *window) cancelBatch() {
	if c.job == nil {
		return
	}
	c.canceling = true
	c.job.cancel()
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
		c.status = fmt.Sprintf("%s · %s", elapsed(c.started), activity)
		return
	}
	if c.canceling {
		activity = "正在取消并清理文件…"
	}
	c.status = fmt.Sprintf("成功 %d · 有提示 %d · 失败 %d · %s · %s",
		c.stream.Succeeded, c.stream.Warned, c.stream.Failed, elapsed(c.started), activity)
}

func elapsed(start time.Time) string {
	return time.Since(start).Truncate(time.Second).String()
}

func (c *window) openOutput() {
	if c.canOpen {
		dir := outputDirectory(c.items[c.focused])
		if err := mygo.Shell.OpenPath(dir); err != nil {
			c.message("无法打开目录", fmt.Sprintf("%s\n%v", dir, err))
		}
	}
}

func (c *window) message(title, text string) {
	c.messageTitle, c.messageText, c.messageOpen = title, text, true
}
