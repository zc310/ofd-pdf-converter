package ui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/haiodo/gowt"
	"github.com/zc310/ofd-pdf-converter/internal/convert"
	"github.com/zc310/ofd-pdf-converter/internal/scan"
)

func (c *window) chooseDirectory() {
	if dir, ok := c.w.DirDialog("添加目录（开始后递归转换）", ""); ok {
		c.addFiles([]string{dir})
	}
}

func (c *window) addFiles(paths []string) {
	if c.job != nil || len(paths) == 0 {
		return
	}
	paths = slices.Clone(paths)
	c.scanning, c.canceling = true, false
	c.started, c.activity = time.Now(), "正在检查所选来源，不展开目录…"
	var sources []scan.Source
	var issues []scan.Issue
	c.job = c.app.Job("添加来源", func(ctx context.Context, _ *gowt.JobProgress) error {
		var err error
		sources, issues, err = scan.Resolve(ctx, paths)
		return err
	})
	c.job.Then(func(err error) {
		c.job, c.scanning = nil, false
		if c.closing {
			c.w.Close()
			return
		}
		if err != nil {
			c.status.SetText("添加已停止：" + err.Error())
			c.refreshSelection()
			return
		}
		for _, source := range sources {
			covered := false
			for _, existing := range c.items {
				if scan.Covered(existing.source, source) {
					covered = true
					break
				}
			}
			if covered {
				continue
			}
			kept := c.items[:0]
			for _, existing := range c.items {
				if scan.Covered(source, existing.source) {
					if needsConversion(existing.state) {
						c.pending--
					}
				} else {
					kept = append(kept, existing)
				}
			}
			clear(c.items[len(kept):])
			c.items = append(kept, item{source: source, request: convert.Request{Input: source.Path}, state: convert.Waiting})
			c.pending++
		}
		c.rebuildRows()
		if len(c.items) > 0 {
			c.table.Select(len(c.items) - 1)
		}
		c.status.SetText(fmt.Sprintf("已登记 %d 个来源；目录将在开始后边检索边转换。", len(c.items)))
		c.refreshSelection()
		if len(issues) > 0 && !errors.Is(err, context.Canceled) {
			var lines []string
			for _, issue := range issues[:min(10, len(issues))] {
				lines = append(lines, fmt.Sprintf("%s：%v", issue.Path, issue.Err))
			}
			if len(issues) > 10 {
				lines = append(lines, fmt.Sprintf("另有 %d 个来源无法添加。", len(issues)-10))
			}
			c.message("部分来源无法添加", strings.Join(lines, "\n"))
		}
	})
	c.refreshSelection()
	c.updateStatus()
}

func (c *window) rebuildRows() {
	c.table.Batch(func() {
		c.table.Clear()
		for i, it := range c.items {
			direction := "目录 · 流式"
			if !it.source.Directory {
				from, to, _ := convert.Direction(it.request.Input)
				direction = strings.ToUpper(from) + " → " + strings.ToUpper(to)
			}
			c.table.Row(filepath.Base(it.request.Input), direction, string(it.state), "")
			c.updateRow(i)
		}
	})
}
