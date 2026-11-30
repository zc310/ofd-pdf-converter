package main_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 在真实 MyGo 驱动下启动窗口，验证图形初始化和命令行来源登记。
// 具体交互及任务生命周期由 internal/ui 中的 MyGo Tester 覆盖。
func TestGUIStartup(t *testing.T) {
	if os.Getenv("OFD_GUI_TEST") != "1" {
		t.Skip("设置 OFD_GUI_TEST=1、OFD_GUI_APP 并提供图形显示后运行")
	}
	binary := os.Getenv("OFD_GUI_APP")
	if binary == "" {
		t.Fatal("请通过 OFD_GUI_APP 指定已构建的 MyGo 程序")
	}
	dir := t.TempDir()
	bad := filepath.Join(dir, "损坏.pdf")
	if err := os.WriteFile(bad, []byte("损坏文档"), 0600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "startup.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, bad)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		log.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	select {
	case err := <-done:
		log.Close()
		data, _ := os.ReadFile(logPath)
		t.Fatalf("MyGo 窗口提前退出：%v\n%s", err, data)
	case <-timer.C:
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
	log.Close()
	data, _ := os.ReadFile(logPath)
	// Mesa/llvmpipe 的软件绘制回退是正常提示，不能当作窗口启动失败。
	if strings.Contains(string(data), "panic:") || strings.Contains(string(data), "fatal error:") {
		t.Fatalf("窗口启动时报告错误：%s", data)
	}
}
