package ui

import (
	"fmt"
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
		mui.Text(ctx, tr("title")).FontSize(22).Bold()
		mui.Text(ctx, fmt.Sprintf(tr("version"), Version)).TextColor(ctx.Theme().TextMuted)
		mui.Text(ctx, tr("aboutIntro"))
		mui.Text(ctx, tr("aboutFeatures"))
		mui.Divider(ctx)
		mui.Text(ctx, tr("project"))
		mui.Link(ctx, projectURL, projectURL)
		mui.Row(ctx).Gap(6).Children(func() {
			mui.Text(ctx, tr("engine"))
			mui.Link(ctx, "zc310/ofd", engineURL)
			mui.Text(ctx, tr("desktop"))
			mui.Link(ctx, "MyGo", mygoURL)
		})
		mui.Text(ctx, tr("license"))
		mui.Spacer(ctx)
		mui.Row(ctx).FillWidth().Justify(mui.End).Children(func() {
			button(ctx, tr("close"), cancelIcon, false, close)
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
			Title: tr("aboutTitle"), Width: aboutWidth, Height: aboutHeight, Parent: c.w,
			Content: mui.View(func(ctx *mui.Context) { aboutView(ctx, w.Close) }),
		})
		_ = w.SetIcon(assets.IconPNG)
		w.OnClosed(func() { c.aboutWindow = nil })
		c.aboutWindow = w
	}
	c.aboutWindow.Show()
	c.aboutWindow.Focus()
}
