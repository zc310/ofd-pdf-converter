package ui

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/egoist/mygo/i18n"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	_ "github.com/egoist/mygo/locales/zh-Hant"
	"github.com/zc310/ofd-pdf-converter/internal/convert"
	"github.com/zc310/ofd-pdf-converter/internal/scan"
)

//go:embed locales/*.json
var localeFiles embed.FS

var messages = func() *i18n.Catalog {
	files, err := fs.Sub(localeFiles, "locales")
	if err != nil {
		panic(err)
	}
	catalog, err := i18n.NewCatalog(files, "zh-Hans")
	if err != nil {
		panic(err)
	}
	i18n.Register(catalog)
	return catalog
}()

func tr(key string) string { return messages.Format(i18n.Locale(), key, nil) }

func defaultOutputDir() string {
	if strings.HasPrefix(i18n.Locale(), "en") {
		return scan.EnglishOutputDir
	}
	return scan.DefaultOutputDir
}

func outputHint() string {
	return strings.ReplaceAll(tr("outputHint"), scan.DefaultOutputDir, defaultOutputDir())
}

func stateText(state convert.State) string {
	switch state {
	case convert.Waiting:
		return tr("waiting")
	case convert.Running:
		return tr("running")
	case convert.Succeeded:
		return tr("success")
	case convert.Warned:
		return tr("warned")
	case convert.Failed:
		return tr("failed")
	case convert.Canceled:
		return tr("canceled")
	default:
		return string(state)
	}
}
