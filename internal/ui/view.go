package ui

import (
	"path/filepath"

	mui "github.com/egoist/mygo/ui"
)

// 操作图标使用 currentColor，随系统明暗主题改变颜色。
var (
	addIcon    = svg(`<svg viewBox="0 0 24 24"><path fill="none" stroke="currentColor" stroke-width="2" d="M12 4v16M4 12h16"/></svg>`)
	folderIcon = svg(`<svg viewBox="0 0 24 24"><path fill="none" stroke="currentColor" stroke-width="2" d="M3 7h7l2-3h9v16H3z"/></svg>`)
	removeIcon = svg(`<svg viewBox="0 0 24 24"><path fill="none" stroke="currentColor" stroke-width="2" d="M4 12h16"/></svg>`)
	clearIcon  = svg(`<svg viewBox="0 0 24 24"><path fill="none" stroke="currentColor" stroke-width="2" d="M4 6h16M9 6V3h6v3M6 6l1 15h10l1-15"/></svg>`)
	startIcon  = svg(`<svg viewBox="0 0 24 24"><path fill="currentColor" d="m7 3 14 9L7 21z"/></svg>`)
	cancelIcon = svg(`<svg viewBox="0 0 24 24"><path fill="none" stroke="currentColor" stroke-width="2" d="m5 5 14 14M5 19 19 5"/></svg>`)
	infoIcon   = svg(`<svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9" fill="none" stroke="currentColor" stroke-width="2"/><path stroke="currentColor" stroke-width="2" d="M12 10v7M12 6v2"/></svg>`)
)

func svg(source string) *mui.SVG { return mui.MustParseSVG([]byte(source)) }

func buttonContent(ctx *mui.Context, label string, icon *mui.SVG) {
	mui.Icon(ctx, icon).Size(16, 16)
	mui.Text(ctx, label).SingleLine()
}

func button(ctx *mui.Context, label string, icon *mui.SVG, disabled bool, action func()) {
	mui.Button(ctx, "").Label(label).Disabled(disabled).
		Children(func() { buttonContent(ctx, label, icon) }).OnClick(action)
}

func (c *window) view(ctx *mui.Context) {
	idle := c.job == nil
	mui.Column(ctx).Fill().Padding(16).Gap(10).Children(func() {
		mui.Row(ctx).Gap(8).Children(func() {
			mui.Text(ctx, "OFD / PDF 转换器").FontSize(22).Bold().Grow(1)
			button(ctx, "关于", infoIcon, c.closing, c.showAbout)
		})
		mui.Text(ctx, "添加文件或目录；目录只登记路径，开始后边检索子目录边转换，不展开文件列表。")
		mui.Row(ctx).Gap(8).Children(func() {
			button(ctx, "添加文件", addIcon, !idle, c.chooseFiles)
			button(ctx, "添加目录", folderIcon, !idle, c.chooseDirectory)
			button(ctx, "移除选中", removeIcon, !idle || len(c.selected) == 0, c.removeSelected)
			button(ctx, "清空", clearIcon, !idle || len(c.items) == 0, c.clearItems)
		})
		c.list.Selected = &c.focused
		before := c.focused
		columns := []mui.TableColumn{
			{Title: "来源 / 勾选多项", Width: 260},
			{Title: "转换方向", Width: 130}, {Title: "状态", Width: 140},
			{Title: "结果 / 输出文件"},
		}
		mui.Table(ctx, &c.list, columns, len(c.items), func(row, col int) {
			if col == 0 {
				mui.Row(ctx).Gap(6).Children(func() {
					checked := c.selected[row]
					mui.Checkbox(ctx, &checked, "").Label("勾选 " + c.rowText(row, 0)).OnChange(func() {
						if checked {
							c.selected[row] = true
						} else {
							delete(c.selected, row)
						}
						c.focused = row
						c.refreshSelection()
					})
					mui.Text(ctx, c.rowText(row, col)).SingleLine()
				})
			} else {
				mui.Text(ctx, c.rowText(row, col)).SingleLine()
			}
		}).Grow(1).MinHeight(100).Label("转换来源")
		if before != c.focused {
			c.selectOnly(c.focused)
		}
		mui.Row(ctx).Gap(8).Children(func() {
			mui.Text(ctx, "输出目录")
			mui.TextInput(ctx, &c.directory).Label("输出目录").
				Placeholder("留空：每个输入文件所在目录下的“转换结果”").Grow(1).Disabled(!idle)
			button(ctx, "选择…", folderIcon, !idle, func() {
				c.folderDialog("选择输出目录", func(path string) { c.directory = path })
			})
		})
		mui.Text(ctx, "已有文件保留，重名自动追加序号。转换不保证完全无损，原数字签名不会随格式转换保留。").
			FontSize(12).TextColor(ctx.Theme().TextMuted)
		mui.Checkbox(ctx, &c.advanced, "高级设置")
		if c.advanced {
			mui.Column(ctx).Gap(6).Children(func() {
				mui.Checkbox(ctx, &c.lossy, "OFD → PDF：有损压缩图片（可能降低画质）").Disabled(!idle)
				mui.Text(ctx, "单独添加的 PDF 可选中后设置打开密码；目录内的加密 PDF 会报告失败。密码仅保存在运行内存中。").FontSize(12)
				mui.Row(ctx).Gap(8).Children(func() {
					mui.Text(ctx, "PDF 密码")
					mui.TextInput(ctx.Key(c.selectedPDF()), &c.password).Password().Label("PDF 打开密码").
						Grow(1).Disabled(!idle || c.selectedPDF() < 0).OnChange(func() {
						if i := c.selectedPDF(); idle && i >= 0 {
							c.items[i].request.Password = c.password
						}
					})
					mui.Text(ctx, c.passwordFor).MaxWidth(220).SingleLine()
				})
			})
		}
		mui.Row(ctx).Gap(8).Children(func() {
			mui.Text(ctx, "选中文件的路径、错误与转换提示").Grow(1)
			button(ctx, "打开输出目录", folderIcon, !c.canOpen, c.openOutput)
		})
		mui.Scroll(ctx).Height(100).Children(func() {
			mui.Text(ctx, c.details).Selectable()
		})
		mui.Row(ctx).Gap(8).Children(func() {
			if !idle {
				mui.Spinner(ctx)
			}
			mui.Text(ctx, c.status).Grow(1).MaxLines(2)
			mui.PrimaryButton(ctx, "").Label("开始转换").Disabled(!idle || c.pending == 0).
				Children(func() { buttonContent(ctx, "开始转换", startIcon) }).OnClick(c.startBatch)
			label := "取消"
			if c.scanning {
				label = "取消添加"
			}
			button(ctx, label, cancelIcon, idle || c.canceling, c.cancelBatch)
		})
	})
	mui.Modal(ctx, &c.messageOpen, func() {
		mui.Text(ctx, c.messageTitle).Bold()
		mui.Scroll(ctx).Height(220).Children(func() { mui.Text(ctx, c.messageText).Selectable() })
		mui.Button(ctx, "关闭").OnClick(func() { c.messageOpen = false })
	}).Width(600)
}

func outputDirectory(it item) string {
	if it.source.Directory {
		return it.summary.OutputDir
	}
	return filepath.Dir(it.result.Output)
}
