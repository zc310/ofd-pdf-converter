package ui

import (
	"os"

	"github.com/ncruces/zenity"
)

func dialogParent(uintptr) []zenity.Option {
	return []zenity.Option{zenity.Attach(os.Getpid())}
}
