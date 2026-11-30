package convert

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestBatchContinuesAfterFailureAndReportsWarnings(t *testing.T) {
	failure := errors.New("损坏的输入")
	requests := []Request{{Input: "bad.pdf"}, {Input: "approx.pdf"}, {Input: "good.ofd"}}
	var completed []Event
	err := runBatch(t.Context(), requests, func(e Event) {
		if e.State != Running {
			completed = append(completed, e)
		}
	}, func(_ context.Context, req Request) (Result, error) {
		switch req.Input {
		case "bad.pdf":
			return Result{}, failure
		case "approx.pdf":
			return Result{Output: "approx.ofd", DiagnosticCount: 1}, nil
		default:
			return Result{Output: "good.pdf"}, nil
		}
	})
	if err != nil || len(completed) != 3 {
		t.Fatalf("队列应继续：%v，%+v", err, completed)
	}
	for i, want := range []State{Failed, Warned, Succeeded} {
		if completed[i].Index != i || completed[i].State != want {
			t.Fatalf("事件 %d：%+v", i, completed[i])
		}
	}
	if !errors.Is(completed[0].Err, failure) {
		t.Fatal("丢失原始错误")
	}
}

func TestBatchCancelStopsRemainingFiles(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	var states []State
	err := runBatch(ctx, make([]Request, 3), func(e Event) {
		if e.State != Running {
			states = append(states, e.State)
		}
	}, func(context.Context, Request) (Result, error) {
		calls++
		cancel()
		return Result{}, context.Canceled
	})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("取消后仍启动任务：调用 %d 次，%v", calls, err)
	}
	if !reflect.DeepEqual(states, []State{Canceled, Canceled, Canceled}) {
		t.Fatalf("未正确标记剩余任务：%v", states)
	}
}
