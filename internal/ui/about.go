package ui

import (
	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"
	"github.com/zc310/ofd-pdf-converter/assets"
)

const projectURL = "https://github.com/zc310/ofd-pdf-converter"

var aboutIcon = func() mui.ImageSource {
	image, err := mui.DecodeImage(assets.IconPNG)
	if err != nil {
		panic(err)
	}
	return image
}()

func aboutView(ctx *mui.Context, close func()) {
	if ctx.Shortcut(0, mui.KeyEscape) {
		close()
	}
	mui.Column(ctx).Fill().Padding(24).Gap(14).Children(func() {
		mui.Image(ctx, aboutIcon).Size(64, 64).AlignSelf(mui.Center)
		mui.Text(ctx, "OFD / PDF 转换器").FontSize(22).Bold()
		mui.Text(ctx, "轻量的 OFD 与 PDF 双向转换桌面工具。")
		mui.Text(ctx, "支持目录边检索边转换、批量处理、重名保护与任务取消。\n文档在本机处理，无需上传。")
		mui.Divider(ctx)
		mui.Text(ctx, "项目地址")
		mui.Link(ctx, projectURL, projectURL)
		mui.Text(ctx, "转换引擎：zc310/ofd · 桌面界面：MyGo\n本项目采用 Apache-2.0 开源许可证。")
		mui.Spacer(ctx)
		button(ctx, "关闭", cancelIcon, false, close)
	})
}

func (c *window) showAbout() {
	if c.closing || c.w == nil {
		return
	}
	if c.aboutWindow == nil {
		var w *mygo.Window
		w = mygo.NewWindow(mygo.WindowOptions{
			Title: "关于 OFD / PDF 转换器", Width: 560, Height: 480, Parent: c.w,
			Content: mui.View(func(ctx *mui.Context) { aboutView(ctx, w.Close) }),
		})
		_ = w.SetIcon(assets.IconPNG)
		w.OnClosed(func() { c.aboutWindow = nil })
		c.aboutWindow = w
	}
	c.aboutWindow.Show()
	c.aboutWindow.Focus()
}
