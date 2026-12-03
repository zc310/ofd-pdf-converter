package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/zc310/ofd-pdf-converter/internal/convert"
	"github.com/zc310/ofd-pdf-converter/internal/scan"
)

func (c *window) startBatch() {
	if c.job != nil || c.pending == 0 {
		return
	}
	type work struct {
		index   int
		source  scan.Source
		request convert.Request
	}
	var works []work
	base := convert.StreamProgress{}
	for i := range c.items {
		it := &c.items[i]
		if !needsConversion(it.state) {
			base.Succeeded += it.summary.Succeeded
			base.Warned += it.summary.Warned
			base.Failed += it.summary.Failed
			continue
		}
		it.state, it.err, it.result, it.summary = convert.Waiting, nil, convert.Result{}, convert.StreamSummary{}
		req := it.request
		req.OutputDir, req.LossyImages = strings.TrimSpace(c.directory), c.lossy
		req.DefaultOutputDir = defaultOutputDir()
		works = append(works, work{i, it.source, req})
	}
	c.started, c.stream = time.Now(), base
	c.activity, c.canceling = tr("converting"), false
	// 只保存最新进度快照，避免小文件处理很快时向 UI 队列堆积事件。
	var mu sync.Mutex
	var latest convert.StreamProgress
	latestIndex, dirty := 0, false
	flush := func() {
		mu.Lock()
		index, snapshot, changed := latestIndex, latest, dirty
		dirty = false
		mu.Unlock()
		if changed {
			c.items[index].summary.StreamProgress = snapshot
			c.stream.Succeeded = base.Succeeded + snapshot.Succeeded
			c.stream.Warned = base.Warned + snapshot.Warned
			c.stream.Failed = base.Failed + snapshot.Failed
			c.activity = snapshot.Input
			if c.focused == index {
				c.refreshSelection()
			}
		}
		c.updateStatus()
	}
	c.runTask(func(ctx context.Context) error {
		for _, w := range works {
			if err := ctx.Err(); err != nil {
				return err
			}
			c.dispatch(func() {
				c.items[w.index].state = convert.Running
			})
			summary, err := convert.RunStream(ctx, w.source, w.request, func(snapshot convert.StreamProgress) {
				mu.Lock()
				latest, latestIndex, dirty = snapshot, w.index, true
				mu.Unlock()
			})
			c.dispatch(func() {
				flush()
				it := &c.items[w.index]
				it.summary, it.err = summary, err
				if !w.source.Directory {
					it.result = summary.LastResult
				}
				switch {
				case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
					it.state = convert.Canceled
				case err != nil || summary.Failed > 0:
					it.state = convert.Failed
				case summary.Warned > 0:
					it.state = convert.Warned
				default:
					it.state = convert.Succeeded
				}
				if !needsConversion(it.state) {
					c.pending--
					it.request.Password = ""
				}
				base.Succeeded += summary.Succeeded
				base.Warned += summary.Warned
				base.Failed += summary.Failed
				c.stream = base
				c.refreshSelection()
			})
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return err
			}
		}
		return ctx.Err()
	}, flush, func(err error) {
		for i := range c.items {
			if c.items[i].state == convert.Waiting || c.items[i].state == convert.Running {
				c.items[i].state, c.items[i].err = convert.Failed, err
				if errors.Is(err, context.Canceled) {
					c.items[i].state = convert.Canceled
				}
			}
		}
		ending := tr("completed")
		if errors.Is(err, context.Canceled) {
			ending = tr("canceled")
		}
		c.status = fmt.Sprintf(tr("finished"),
			c.stream.Succeeded, c.stream.Warned, c.stream.Failed, ending, elapsed(c.started))
		c.refreshSelection()
		if c.closing {
			c.close()
		}
	})
	c.refreshSelection()
	c.updateStatus()
}
