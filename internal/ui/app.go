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
	mygo.App.SetLanguages("zh-Hans", "zh-Hant", "en")
	mygo.App.WhenReady(func() {
		mygo.App.SetName(tr("title"))
		c := newWindow()
		c.w = mygo.NewWindow(mygo.WindowOptions{
			Title: tr("title"), Width: 900, Height: 640,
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
			c.message(tr("iconError"), err.Error())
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
		status: tr("initial"),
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
		c.status = tr("stopping")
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
	c.status = tr("initial")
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
	c.status = fmt.Sprintf(tr("sourceCount"), len(c.items))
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
	c.password, c.passwordFor = "", tr("selectPDF")
	if i := c.selectedPDF(); i >= 0 {
		c.password = c.items[i].request.Password
		c.passwordFor = c.rowText(i, 0)
	}
	c.canOpen = false
	details := ""
	if i := c.focused; i >= 0 && i < len(c.items) {
		it := c.items[i]
		details = fmt.Sprintf(tr("inputState"), it.request.Input, stateText(it.state))
		if it.request.RelativeDir != "" {
			details += tr("relative") + it.request.RelativeDir
		}
		if it.source.Directory {
			details += fmt.Sprintf(tr("streamDetails"),
				it.summary.Succeeded, it.summary.Warned, it.summary.Failed)
			if it.summary.Input != "" {
				details += tr("recent") + it.summary.Input
			}
			if it.summary.OutputDir != "" {
				details += tr("outputLocation") + it.summary.OutputDir
			}
			c.canOpen = it.summary.Succeeded+it.summary.Warned > 0
		}
		if it.result.Output != "" {
			details += tr("output") + it.result.Output
			c.canOpen = true
		}
		if it.err != nil {
			if it.state == convert.Canceled {
				details += tr("canceledKeep")
				if it.err != context.Canceled && it.err != context.DeadlineExceeded {
					details += tr("detail") + it.err.Error()
				}
			} else {
				details += tr("error") + it.err.Error()
			}
		}
		for _, d := range it.result.Diagnostics {
			location := ""
			if d.Page > 0 {
				location = fmt.Sprintf(tr("page"), d.Page)
			}
			details += fmt.Sprintf(tr("diagnostic"), location, d.Code, d.Message)
		}
		if extra := it.result.DiagnosticCount - len(it.result.Diagnostics); extra > 0 {
			details += fmt.Sprintf(tr("moreWarnings"), extra)
		}
		if it.source.Directory {
			for _, detail := range it.summary.Details {
				details += "\n" + detail
			}
			if extra := it.summary.DetailCount - len(it.summary.Details); extra > 0 {
				details += fmt.Sprintf(tr("moreDetails"), extra)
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
			activity = tr("stoppingScan")
		}
		c.status = fmt.Sprintf("%s · %s", elapsed(c.started), activity)
		return
	}
	if c.canceling {
		activity = tr("cancelCleaning")
	}
	c.status = fmt.Sprintf(tr("progress"),
		c.stream.Succeeded, c.stream.Warned, c.stream.Failed, elapsed(c.started), activity)
}

func elapsed(start time.Time) string {
	return time.Since(start).Truncate(time.Second).String()
}

func (c *window) openOutput() {
	if c.canOpen {
		dir := outputDirectory(c.items[c.focused])
		if err := mygo.Shell.OpenPath(dir); err != nil {
			c.message(tr("openError"), fmt.Sprintf("%s\n%v", dir, err))
		}
	}
}

func (c *window) message(title, text string) {
	c.messageTitle, c.messageText, c.messageOpen = title, text, true
}
