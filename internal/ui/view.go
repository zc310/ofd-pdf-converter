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
			mui.Text(ctx, tr("title")).FontSize(22).Bold().Grow(1)
			button(ctx, tr("about"), infoIcon, c.closing, c.showAbout)
		})
		mui.Text(ctx, tr("intro"))
		mui.Row(ctx).Gap(8).Children(func() {
			button(ctx, tr("addFiles"), addIcon, !idle, c.chooseFiles)
			button(ctx, tr("addFolder"), folderIcon, !idle, c.chooseDirectory)
			button(ctx, tr("remove"), removeIcon, !idle || len(c.selected) == 0, c.removeSelected)
			button(ctx, tr("clear"), clearIcon, !idle || len(c.items) == 0, c.clearItems)
		})
		c.list.Selected = &c.focused
		before := c.focused
		columns := []mui.TableColumn{
			{Title: tr("sources"), Width: 260},
			{Title: tr("direction"), Width: 130}, {Title: tr("state"), Width: 140},
			{Title: tr("result")},
		}
		mui.Table(ctx, &c.list, columns, len(c.items), func(row, col int) {
			if col == 0 {
				mui.Row(ctx).Gap(6).Children(func() {
					checked := c.selected[row]
					mui.Checkbox(ctx, &checked, "").Label(tr("check") + c.rowText(row, 0)).OnChange(func() {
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
		}).Grow(1).MinHeight(100).Label(tr("sourceLabel"))
		if before != c.focused {
			c.selectOnly(c.focused)
		}
		mui.Row(ctx).Gap(8).Children(func() {
			mui.Text(ctx, tr("outputDir"))
			mui.TextInput(ctx, &c.directory).Label(tr("outputDir")).
				Placeholder(outputHint()).Grow(1).Disabled(!idle)
			button(ctx, tr("choose"), folderIcon, !idle, func() {
				c.folderDialog(tr("chooseOutput"), func(path string) { c.directory = path })
			})
		})
		mui.Text(ctx, tr("warning")).
			FontSize(12).TextColor(ctx.Theme().TextMuted)
		mui.Checkbox(ctx, &c.advanced, tr("advanced"))
		if c.advanced {
			mui.Column(ctx).Gap(6).Children(func() {
				mui.Checkbox(ctx, &c.lossy, tr("lossy")).Disabled(!idle)
				mui.Text(ctx, tr("passwordHint")).FontSize(12)
				mui.Row(ctx).Gap(8).Children(func() {
					mui.Text(ctx, tr("password"))
					mui.TextInput(ctx.Key(c.selectedPDF()), &c.password).Password().Label(tr("openPassword")).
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
			mui.Text(ctx, tr("detailsHint")).Grow(1)
			button(ctx, tr("openOutput"), folderIcon, !c.canOpen, c.openOutput)
		})
		mui.Scroll(ctx).Height(100).Children(func() {
			mui.Text(ctx, c.details).Selectable()
		})
		mui.Row(ctx).Gap(8).Children(func() {
			if !idle {
				mui.Spinner(ctx)
			}
			mui.Text(ctx, c.status).Grow(1).MaxLines(2)
			mui.PrimaryButton(ctx, "").Label(tr("start")).Disabled(!idle || c.pending == 0).
				Children(func() { buttonContent(ctx, tr("start"), startIcon) }).OnClick(c.startBatch)
			label := tr("cancel")
			if c.scanning {
				label = tr("cancelAdding")
			}
			button(ctx, label, cancelIcon, idle || c.canceling, c.cancelBatch)
		})
	})
	mui.Modal(ctx, &c.messageOpen, func() {
		mui.Text(ctx, c.messageTitle).Bold()
		mui.Scroll(ctx).Height(220).Children(func() { mui.Text(ctx, c.messageText).Selectable() })
		mui.Button(ctx, tr("close")).OnClick(func() { c.messageOpen = false })
	}).Width(600)
}

func outputDirectory(it item) string {
	if it.source.Directory {
		return it.summary.OutputDir
	}
	return filepath.Dir(it.result.Output)
}
