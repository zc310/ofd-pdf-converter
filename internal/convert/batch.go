package convert

import (
	"context"
	"errors"
)

// State 表示任务状态，供界面和批量调用方使用。
type State string

const (
	Waiting   State = "等待"
	Running   State = "正在转换"
	Succeeded State = "成功"
	Warned    State = "完成但有提示"
	Failed    State = "失败"
	Canceled  State = "已取消"
)

// Event 描述队列中某个任务的状态变化。Index 对应传入请求切片的位置。
type Event struct {
	Index  int
	State  State
	Result Result
	Err    error
}

// RunBatch 按顺序转换；单文件失败后继续，取消后标记剩余任务并停止。
// notify 在调用协程中同步执行，更新界面时必须切换到 UI 线程。
func RunBatch(ctx context.Context, requests []Request, notify func(Event)) error {
	return runBatch(ctx, requests, notify, Convert)
}

func runBatch(ctx context.Context, requests []Request, notify func(Event), run func(context.Context, Request) (Result, error)) error {
	emit := func(event Event) {
		if notify != nil {
			notify(event)
		}
	}
	for i, req := range requests {
		if err := ctx.Err(); err != nil {
			for j := i; j < len(requests); j++ {
				emit(Event{Index: j, State: Canceled, Err: err})
			}
			return err
		}
		emit(Event{Index: i, State: Running})
		result, err := run(ctx, req)
		state := Succeeded
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			state = Canceled
		case err != nil:
			state = Failed
		case result.DiagnosticCount > 0:
			state = Warned
		}
		emit(Event{Index: i, State: state, Result: result, Err: err})
	}
	return ctx.Err()
}
