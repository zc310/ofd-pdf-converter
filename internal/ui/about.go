package ui

import (
	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"
	"github.com/zc310/ofd-pdf-converter/assets"
)

const (
	projectURL  = "https://github.com/zc310/ofd-pdf-converter"
	engineURL   = "https://github.com/zc310/ofd"
	mygoURL     = "https://github.com/egoist/mygo"
	aboutWidth  = 560
	aboutHeight = 520
)

// Version 由发行脚本在构建时注入；直接运行源码时显示 dev。
var Version = "dev"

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
		mui.Text(ctx, "版本："+Version).TextColor(ctx.Theme().TextMuted)
		mui.Text(ctx, "轻量的 OFD 与 PDF 双向转换桌面工具。")
		mui.Text(ctx, "支持目录边检索边转换、批量处理、重名保护与任务取消。\n文档在本机处理，无需上传。")
		mui.Divider(ctx)
		mui.Text(ctx, "项目地址")
		mui.Link(ctx, projectURL, projectURL)
		mui.Row(ctx).Gap(6).Children(func() {
			mui.Text(ctx, "转换引擎：")
			mui.Link(ctx, "zc310/ofd", engineURL)
			mui.Text(ctx, "· 桌面界面：")
			mui.Link(ctx, "MyGo", mygoURL)
		})
		mui.Text(ctx, "本项目采用 Apache-2.0 开源许可证。")
		mui.Spacer(ctx)
		mui.Row(ctx).FillWidth().Justify(mui.End).Children(func() {
			button(ctx, "关闭", cancelIcon, false, close)
		})
	})
}

func (c *window) showAbout() {
	if c.closing || c.w == nil {
		return
	}
	if c.aboutWindow == nil {
		var w *mygo.Window
		w = mygo.NewWindow(mygo.WindowOptions{
			Title: "关于 OFD / PDF 转换器", Width: aboutWidth, Height: aboutHeight, Parent: c.w,
			Content: mui.View(func(ctx *mui.Context) { aboutView(ctx, w.Close) }),
		})
		_ = w.SetIcon(assets.IconPNG)
		w.OnClosed(func() { c.aboutWindow = nil })
		c.aboutWindow = w
	}
	c.aboutWindow.Show()
	c.aboutWindow.Focus()
}
