package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	mui "github.com/egoist/mygo/ui"
	"github.com/zc310/ofd-pdf-converter/internal/convert"
)

// 三种语言必须提供相同的消息和格式参数，避免运行时回退或显示格式错误。
func TestMessageCatalogs(t *testing.T) {
	verbs := regexp.MustCompile(`%[ds]`)
	var source map[string]string
	for _, lang := range []string{"zh-Hans", "zh-Hant", "en"} {
		data, err := localeFiles.ReadFile("locales/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var entries map[string]string
		if err := json.Unmarshal(data, &entries); err != nil {
			t.Fatal(err)
		}
		if source == nil {
			source = entries
		}
		if len(entries) != len(source) {
			t.Errorf("%s 消息数量不一致", lang)
		}
		for key, original := range source {
			value, ok := entries[key]
			if !ok || value == "" {
				t.Errorf("%s 缺少消息 %s", lang, key)
				continue
			}
			if !slices.Equal(verbs.FindAllString(original, -1), verbs.FindAllString(value, -1)) {
				t.Errorf("%s 消息 %s 的格式参数不一致", lang, key)
			}
			_, resolved, ok := messages.Message(lang, key)
			if !ok || resolved != lang {
				t.Errorf("%s 消息 %s 无法解析（使用 %s）", lang, key, resolved)
			}
		}
	}
}

// 使用独立进程验证 MyGo 的语言选择和实际视图，避免全局语言状态影响其他测试。
func TestLocalizedView(t *testing.T) {
	if lang := os.Getenv("OFD_TEST_LANGUAGE"); lang != "" {
		want := map[string]string{"zh-Hans": "添加文件", "zh-Hant": "新增檔案", "en": "Add files"}[lang]
		c := newWindow()
		view := mui.NewTester(c.view, 900, 640)
		view.Frame()
		if _, ok := view.AccessByRole(mui.RoleButton, want); !ok {
			t.Fatalf("%s 缺少按钮 %q", lang, want)
		}
		expected := map[string]string{"zh-Hans": "正在转换", "zh-Hant": "正在轉換", "en": "Converting"}[lang]
		if got := stateText(convert.Running); got != expected {
			t.Fatalf("%s 状态 = %q", lang, got)
		}
		if lang == "en" {
			if hint := outputHint(); !strings.Contains(hint, "Conversion Results") || strings.Contains(hint, "转换结果") {
				t.Fatalf("英文输出提示错误：%q", hint)
			}
			h := newHarness(t)
			dir := t.TempDir()
			input := sampleOFD(t, dir)
			h.c.addFiles([]string{input})
			h.wait(t)
			h.click(t, "Convert")
			h.wait(t)
			output := filepath.Join(dir, "Conversion Results", "示例.pdf")
			if _, err := os.Stat(output); err != nil {
				t.Fatalf("英文默认输出路径错误：%v", err)
			}
		}
		return
	}
	for _, lang := range []string{"zh-Hans", "zh-Hant", "en"} {
		t.Run(lang, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestLocalizedView$")
			for _, entry := range os.Environ() {
				if !strings.HasPrefix(entry, "MYGO_LOCALE=") && !strings.HasPrefix(entry, "OFD_TEST_LANGUAGE=") {
					cmd.Env = append(cmd.Env, entry)
				}
			}
			cmd.Env = append(cmd.Env, "MYGO_LOCALE="+lang, "OFD_TEST_LANGUAGE="+lang)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("语言 %s：%v\n%s", lang, err, output)
			}
		})
	}
}

func TestLocalizedMessages(t *testing.T) {
	for _, tc := range []struct {
		lang, title, status string
	}{
		{"zh-Hans", "OFD / PDF 转换器", "成功 2"},
		{"zh-Hant", "OFD / PDF 轉換器", "成功 2"},
		{"en", "OFD / PDF Converter", "2 succeeded"},
	} {
		if got := messages.Format(tc.lang, "title", nil); got != tc.title {
			t.Errorf("%s 标题 = %q", tc.lang, got)
		}
		got := fmt.Sprintf(messages.Format(tc.lang, "counts", nil), 2, 1, 0)
		if !strings.Contains(got, tc.status) || strings.Contains(got, "%!") {
			t.Errorf("%s 状态 = %q", tc.lang, got)
		}
	}
}
