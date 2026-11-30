package ui

import (
	"fmt"
	"os/exec"
	"runtime"

	"github.com/haiodo/gowt"
	"github.com/haiodo/gowt/icons"
)

const projectURL = "https://github.com/zc310/ofd-pdf-converter"

// button 为文字按钮添加原生图标，系统缺少相应图标时由 gowt 使用内置图标。
func (c *window) button(text, icon string, opts ...gowt.Option) gowt.Option {
	return gowt.Button(text, append(opts, gowt.Init(func(b *gowt.ButtonView) {
		update := func() { b.SetImage(icons.Get(c.app, icon, icons.Size(16))) }
		update()
		c.app.OnThemeChange(func(bool) {
			if !b.Unwrap().IsDisposed() {
				update()
			}
		})
	}))...)
}

func (c *window) showAbout() {
	if c.closing {
		return
	}
	if c.aboutWindow == nil {
		w := c.app.Window("关于 OFD / PDF 转换器", gowt.ID("about-window"), gowt.Padding(20), gowt.Gap(12))
		w.SetSize(540, 380)
		w.SetMinSize(500, 360)
		w.Add(
			gowt.Label("OFD / PDF 转换器", gowt.Typeface(gowt.Type.Title)),
			gowt.Label("轻量的 OFD 与 PDF 双向转换桌面工具。", gowt.GrowX(), gowt.Wrap()),
			gowt.Label("支持目录边检索边转换、批量处理、重名保护与任务取消。\n文档在本机处理，无需上传。",
				gowt.GrowX(), gowt.Wrap()),
			gowt.Separator(gowt.GrowX()),
			gowt.Label("项目地址", gowt.Typeface(gowt.Type.BodyStrong)),
			gowt.Link(`<a href="project">`+projectURL+`</a>`,
				gowt.ID("project-link"), gowt.GrowX(), gowt.OnClick(func(string) { c.openProject() })),
			gowt.Label("转换引擎：zc310/ofd · 原生界面：gowt\n本项目采用 Apache-2.0 开源许可证。",
				gowt.GrowX(), gowt.Wrap()),
			gowt.Spacer(),
			gowt.HBox(gowt.GrowX(), gowt.Spacer(),
				c.button("关闭", "close", gowt.ID("about-close"), gowt.OnClick(w.Close))))
		w.OnKey("Esc", w.Close)
		w.OnClose(func() bool {
			c.aboutWindow = nil
			return true
		})
		// 使用普通窗口，避免 Linux 浮层在焦点变化后立即自动隐藏。
		parent, bounds := c.w.Unwrap().GetBounds(), w.Unwrap().GetBounds()
		area := c.w.Unwrap().GetMonitor().GetClientArea()
		x := parent.X + (parent.Width-bounds.Width)/2
		y := parent.Y + (parent.Height-bounds.Height)/2
		x = max(area.X, min(x, area.X+area.Width-bounds.Width))
		y = max(area.Y, min(y, area.Y+area.Height-bounds.Height))
		w.Unwrap().SetLocation(x, y)
		c.aboutWindow = w
	}
	c.aboutWindow.Show()
	c.aboutWindow.Unwrap().ForceActive()
}

func (c *window) openProject() {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", projectURL)
	case "darwin":
		cmd = exec.Command("open", projectURL)
	default:
		cmd = exec.Command("xdg-open", projectURL)
	}
	if err := cmd.Start(); err != nil {
		c.message("无法打开项目地址", fmt.Sprintf("%s\n%v", projectURL, err))
		return
	}
	go func() { _ = cmd.Wait() }()
}
