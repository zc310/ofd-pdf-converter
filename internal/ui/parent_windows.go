package ui

import "github.com/ncruces/zenity"

func dialogParent(handle uintptr) []zenity.Option {
	return []zenity.Option{zenity.Attach(handle)}
}
