package ui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	mui "github.com/egoist/mygo/ui"
	"github.com/zc310/ofd-pdf-converter/internal/convert"
	"github.com/zc310/ofd-pdf-converter/internal/scan"
)

func (c *window) chooseDirectory() {
	c.folderDialog(tr("folderTitle"), func(path string) { c.addFiles([]string{path}) })
}

func (c *window) addFiles(paths []string) {
	if c.job != nil || len(paths) == 0 {
		return
	}
	paths = slices.Clone(paths)
	c.scanning, c.canceling = true, false
	c.started, c.activity = time.Now(), tr("checking")
	var sources []scan.Source
	var issues []scan.Issue
	c.runTask(func(ctx context.Context) error {
		var err error
		sources, issues, err = scan.Resolve(ctx, paths)
		return err
	}, nil, func(err error) {
		c.scanning = false
		if c.closing {
			c.close()
			return
		}
		if err != nil {
			c.status = tr("addingStopped") + err.Error()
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
			c.selectOnly(len(c.items) - 1)
		}
		c.status = fmt.Sprintf(tr("registered"), len(c.items))
		c.refreshSelection()
		if len(issues) > 0 && !errors.Is(err, context.Canceled) {
			var lines []string
			for _, issue := range issues[:min(10, len(issues))] {
				lines = append(lines, fmt.Sprintf("%s：%v", issue.Path, issue.Err))
			}
			if len(issues) > 10 {
				lines = append(lines, fmt.Sprintf(tr("moreSources"), len(issues)-10))
			}
			c.message(tr("sourcesError"), strings.Join(lines, "\n"))
		}
	})
	c.refreshSelection()
	c.updateStatus()
}

func (c *window) rebuildRows() {
	c.selected, c.focused = make(map[int]bool), -1
	c.list = mui.ListState{}
}

func (c *window) rowText(index, column int) string {
	it := c.items[index]
	switch column {
	case 0:
		return filepath.Base(it.request.Input)
	case 1:
		if it.source.Directory {
			return tr("streamFolder")
		}
		from, to, _ := convert.Direction(it.request.Input)
		return strings.ToUpper(from) + " → " + strings.ToUpper(to)
	case 2:
		return stateText(it.state)
	default:
		if it.source.Directory {
			return fmt.Sprintf(tr("counts"), it.summary.Succeeded, it.summary.Warned, it.summary.Failed)
		}
		return it.result.Output
	}
}
