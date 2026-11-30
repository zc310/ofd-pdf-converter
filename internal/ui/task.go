package ui

import (
	"context"
	"time"
)

type task struct {
	cancel context.CancelFunc
}

// runTask 将任务放在后台，进度按固定频率合并，完成和窗口关闭均回到 MyGo 主线程。
// work 返回前必须完成所有同步界面更新，保证完成回调之后不再访问已关闭的窗口。
func (c *window) runTask(work func(context.Context) error, flush func(), done func(error)) {
	ctx, cancel := context.WithCancel(context.Background())
	c.job = &task{cancel: cancel}
	result := make(chan error, 1)
	go func() { result <- work(ctx) }()
	go func() {
		defer cancel()
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				c.dispatch(func() {
					if flush != nil {
						flush()
					}
					c.updateStatus()
				})
			case err := <-result:
				c.dispatch(func() {
					if flush != nil {
						flush()
					}
					c.job = nil
					done(err)
				})
				return
			}
		}
	}()
}
