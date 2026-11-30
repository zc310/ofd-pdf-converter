package ui

import "github.com/ncruces/zenity"

// MyGo 的 Linux NativeHandle 是 GtkWindow*，不能作为 zenity 所需的 X11 窗口 ID。
// 不传入无效的句柄；对话框仍使用 modal，并可由任务上下文取消。
func dialogParent(uintptr) []zenity.Option { return nil }
