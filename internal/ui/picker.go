package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/ncruces/zenity"
)

type fileChooser interface {
	files(context.Context, ...zenity.Option) ([]string, error)
	folder(context.Context, ...zenity.Option) (string, error)
}

type nativeChooser struct{}

func (nativeChooser) files(ctx context.Context, opts ...zenity.Option) ([]string, error) {
	return zenity.SelectFileMultiple(append(opts, zenity.Context(ctx))...)
}

func (nativeChooser) folder(ctx context.Context, opts ...zenity.Option) (string, error) {
	return zenity.SelectFile(append(opts, zenity.Directory(), zenity.Context(ctx))...)
}

func (c *window) chooseFiles() {
	c.selectPaths("添加 OFD / PDF 文件", false, func(paths []string) { c.addFiles(paths) })
}

func (c *window) folderDialog(title string, chosen func(string)) {
	c.selectPaths(title, true, func(paths []string) {
		if len(paths) > 0 {
			chosen(paths[0])
		}
	})
}

// 对话框在后台运行，并传入父窗口及取消上下文；关闭程序时先等待对话框退出。
func (c *window) selectPaths(title string, directory bool, chosen func([]string)) {
	if c.job != nil || c.closing {
		return
	}
	opts := []zenity.Option{zenity.Title(title), zenity.Modal()}
	if c.w != nil {
		opts = append(opts, dialogParent(c.w.NativeHandle())...)
	}
	if directory && c.directory != "" {
		opts = append(opts, zenity.Filename(filepath.Clean(c.directory)+string(os.PathSeparator)))
	}
	if !directory {
		opts = append(opts, zenity.FileFilter{
			Name: "OFD / PDF 文件", Patterns: []string{"*.ofd", "*.pdf"}, CaseFold: true,
		})
	}
	c.scanning, c.canceling = true, false
	c.started, c.activity = time.Now(), "等待选择文件或目录…"
	var paths []string
	c.runTask(func(ctx context.Context) error {
		if directory {
			path, err := c.chooser.folder(ctx, opts...)
			if path != "" {
				paths = []string{path}
			}
			return err
		}
		var err error
		paths, err = c.chooser.files(ctx, opts...)
		return err
	}, nil, func(err error) {
		c.scanning = false
		if c.closing {
			c.close()
			return
		}
		c.refreshSelection()
		switch {
		case errors.Is(err, zenity.ErrCanceled), errors.Is(err, context.Canceled):
			c.status = "已取消选择。"
		case err != nil:
			c.status = "无法打开文件选择对话框。"
			c.message("无法选择文件或目录", err.Error())
		default:
			c.status = "请选择来源，然后开始转换。"
			chosen(paths)
		}
	})
	c.refreshSelection()
	c.updateStatus()
}
