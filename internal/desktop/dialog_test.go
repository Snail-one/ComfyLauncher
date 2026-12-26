package desktop

import (
	"golang.org/x/sys/windows"
	"os"
	"runtime"
	"testing"
	"unsafe"
)

// Exercise only synthetic prompts. No service or update commands are invoked.
func TestDialogDesktop(t *testing.T) {
	if os.Getenv("COMFY_POPUP_TEST") != "1" {
		t.Skip("requires desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	prev := hwnd
	defer func() { hwnd = prev }()
	var keys []uintptr
	var checked bool
	handler := func(h, m, w, l uintptr) uintptr {
		if m == 275 && modal != nil {
			call("KillTimer", h, w)
			d := modal
			region := ink("CreateRectRgn", 0, 0, 0, 0)
			checked = call("GetWindowRgn", d.h, region) != 0 && ink("PtInRegion", region, 0, 0) == 0
			ink("DeleteObject", region)
			for _, k := range keys {
				call("PostMessageW", d.h, 256, k, 0)
			}
			return 0
		}
		return call("DefWindowProcW", h, m, w, l)
	}
	name := str("ComfyLauncher.TestDialogOwner")
	wc := windowClass{proc: windows.NewCallback(handler), instance: instance, name: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	if call("RegisterClassExW", ptr(&wc)) == 0 {
		t.Fatal("owner")
	}
	defer call("UnregisterClassW", name, instance)
	hwnd = call("CreateWindowExW", 0, name, str("test"), 0, 0, 0, 1, 1, 0, 0, instance, 0)
	defer call("DestroyWindow", hwnd)
	for _, tc := range []struct {
		keys []uintptr
		want bool
	}{{[]uintptr{13}, false}, {[]uintptr{9, 13}, true}, {[]uintptr{27}, false}} {
		keys = tc.keys
		checked = false
		call("SetTimer", hwnd, 9, 90, 0)
		got := confirm("确认窗口测试", "仅测试按钮和键盘操作，不会停止服务。", "确认", true)
		if got != tc.want || !checked || modal != nil || call("IsWindowEnabled", hwnd) == 0 {
			t.Fatalf("%v: %v %v", keys, got, checked)
		}
	}
	for i, seq := range [][]uintptr{{13}, {9, 13}, {9, 9, 13}} {
		keys = seq
		d := prompt{title: "端口不可用", message: "测试端口冲突", action: "使用新端口", offerRetry: true}
		call("SetTimer", hwnd, 9, 90, 0)
		if d.run() != (i == 2) || d.retried != (i == 1) {
			t.Fatalf("port dialog keys %v", keys)
		}
	}
	keys = []uintptr{27}
	call("SetTimer", hwnd, 9, 90, 0)
	showError("这是测试提示，不影响正在运行的服务。")
}
