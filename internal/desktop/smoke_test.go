package desktop

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// Run explicitly on a Windows desktop. The test copy never starts ComfyUI.
func TestTraySmoke(t *testing.T) {
	if os.Getenv("COMFY_TRAY_TEST") != "1" {
		t.Skip("desktop integration")
	}
	if call("FindWindowW", str(app), 0) != 0 {
		t.Skip("launcher already open")
	}
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "..", "ComfyLauncher.exe"))
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "ComfyLauncher.exe")
	if err = os.WriteFile(exe, data, 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(dir, "ComfyLauncher"), 0755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "ComfyLauncher", "launcher.json"), []byte(`{"AutoStart":false,"AutoBrowser":false,"Port":48966}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "main.py"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		h := call("FindWindowW", str(app), 0)
		if h == 0 {
			continue
		}
		var pid uint32
		thread := call("GetWindowThreadProcessId", h, ptr(&pid))
		if int(pid) != cmd.Process.Pid {
			continue
		}
		var title [200]uint16
		call("GetWindowTextW", h, ptr(&title), 200)
		s := windows.UTF16ToString(title[:])
		if strings.Contains(s, "未启动") {
			t.Log(s)
			files, err := os.ReadDir(filepath.Join(dir, "ComfyLauncher"))
			if err != nil || len(files) != 1 || files[0].Name() != "launcher.json" {
				t.Errorf("unexpected launcher files: %v %v", files, err)
			}
			note = notify{size: uint32(unsafe.Sizeof(note)), hwnd: h, id: 1}
			shell.NewProc("Shell_NotifyIconW").Call(2, ptr(&note))
			call("PostThreadMessageW", thread, 18, 0, 0)
			return
		}
	}
	t.Fatal("tray did not reach idle state")
}
