package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestProbe(t *testing.T) {
	for body, want := range map[string]string{`{"system":{"comfyui_version":"0.50"}}`: "ready", "not ComfyUI": "busy"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		got := probe(s.URL)
		s.Close()
		if got != want || probe(s.URL) != "free" {
			t.Fatal(got)
		}
	}
}
func TestJob(t *testing.T) {
	old := home
	defer func() { home = old }()
	home = t.TempDir()
	t.Setenv("TEMP", home)
	l, err := lockPort()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = lockPort(); err == nil {
		t.Fatal("duplicate lock")
	}
	windows.CloseHandle(l)

	if err := os.WriteFile(filepath.Join(home, "worker.cmd"), []byte("@echo off\r\necho started\r\nping -n 20 127.0.0.1 >nul\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	probing = true
	defer func() { probing = false }()
	ch := make(chan error, 1)
	go func() {
		ch <- command(true, "cmd.exe", "/d", "/c", "worker.cmd")
	}()
	timeout := time.After(8 * time.Second)
	killed := false
	for {
		select {
		case fn := <-events:
			fn()
			if !killed && current != 0 && len(lines) > 0 && strings.HasSuffix(lines[len(lines)-1], "started") {
				time.Sleep(150 * time.Millisecond)
				if e := windows.TerminateJobObject(current, 1); e != nil {
					t.Fatal(e)
				}
				killed = true
			}
		case e := <-ch:
			if !killed || e == nil {
				t.Fatal("job", e)
			}
			return
		case <-timeout:
			t.Fatal("timeout")
		}
	}
}
func TestWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e := rich.Load(); e != nil {
		t.Fatal(e)
	}
	instance, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	name := str("ComfyLauncher.TestPanel")
	wc := windowClass{proc: windows.NewCallback(dispatch), instance: instance, name: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	if call("RegisterClassExW", ptr(&wc)) == 0 {
		t.Fatal("registration")
	}
	defer call("UnregisterClassW", name, instance)
	hwnd = call("CreateWindowExW", 0, name, str("test"), 0x2cf0000, 0, 0, 960, 600, 0, 0, instance, 0)
	if hwnd == 0 {
		t.Fatal("window")
	}
	defer call("DestroyWindow", hwnd)
	lines = nil
	buildControls()
	defer hide()
	if edit == 0 || search == 0 {
		t.Fatal("controls")
	}
	for _, d := range []int{96, 120, 144, 192, 288, 384, 96} {
		setDPI(d)
		call("SetWindowPos", hwnd, 0, 0, 0, px(940), px(560), 0x16)
		layout()
		var a, b [4]int32
		call("GetWindowRect", controls[len(controls)-1], ptr(&a))
		call("GetWindowRect", edit, ptr(&b))
		if a[2] > b[2] || a[3] > b[1] || a[3]-a[1] != int32(px(30)) {
			t.Fatal(d, a, b)
		}
	}
	dc := call("GetDC", hwnd)
	for _, c := range controls {
		send(c, 0x318, dc, 4)
	}
	call("ReleaseDC", hwnd, dc)
	addLine("INFO  你好")
	addLine("ERROR  missing")
	call("SetWindowTextW", search, str("missing"))
	flushLines()
	button(101)
	var span [2]int32
	send(edit, 176, ptr(&span[0]), ptr(&span[1]))
	if span[1]-span[0] != 7 {
		t.Fatal("search", span, send(edit, 14, 0, 0))
	}
	button(104)
	addLine("[WARNING] 目录 C:\\test {中文} ✅")
	addLine("[DONE] 启动成功")
	addLine("[ERROR] something failed")
	flushLines()
	if counts != [5]int{0, 0, 1, 1, 1} {
		t.Fatal(counts)
	}
	button(108)
	var rendered [512]uint16
	text := func() string {
		call("GetWindowTextW", edit, ptr(&rendered[0]), 512)
		return windows.UTF16ToString(rendered[:])
	}
	if got := text(); !strings.Contains(got, "目录 C:\\test {中文} ✅") || strings.Contains(got, "ERROR") {
		t.Fatal(got)
	}
	addLine("[WARNING] another warning")
	flushLines()
	if got := text(); strings.Count(got, "WARN") != 2 || !strings.Contains(got, "another warning") {
		t.Fatal(got)
	}
	button(109)
	if got := text(); !strings.Contains(got, "ERROR") || strings.Contains(got, "WARN") {
		t.Fatal(got)
	}
	button(106)
	button(104)
	hide()
	for i := 0; i < 2005; i++ {
		addLine(fmt.Sprintf("line %d", i))
	}
	buildControls()
	if len(lines) != 2000 || send(edit, 186, 0, 0) != 2001 {
		t.Fatal("history", len(lines), send(edit, 186, 0, 0))
	}
	addLine("[ERROR] final")
	flushLines()
	if counts[1] != 1999 || counts[3] != 1 || send(edit, 186, 0, 0) != 2001 {
		t.Fatal("trim", counts, send(edit, 186, 0, 0))
	}
}

func TestDPISizes(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory").Find(); err != nil {
		t.Fatal(err)
	}
	old := dpi
	defer func() { dpi = old }()
	for _, scale := range []int{100, 125, 150, 175, 200, 225, 250, 300, 350, 400} {
		dpi = 96 * scale / 100
		n := call("GetSystemMetricsForDpi", 49, uintptr(dpi))
		if n == 0 || px(16) != uintptr(16*scale/100) {
			t.Fatal(scale, n)
		}
		state = "未启动"
		gray := icon(n)
		state = "运行中"
		h := icon(n)
		state = "未启动"
		if gray == 0 || gray == h || gray == call("LoadIconW", 0, 32512) {
			t.Fatal("invalid gray icon", n)
		}
		if h == 0 || h == call("LoadIconW", 0, 32512) {
			t.Fatal("invalid official icon", n)
		}
		t.Logf("%d%%: %d px, toolbar height %d", scale, n, px(30))
	}
}

func TestMenuPadding(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	row := [6]uint32{1, 0, 90}
	if !menuPadding(0x2c, ptr(&row)) || row[3] != 1 || row[4] != uint32((taskbarDPI()*8+48)/96) {
		t.Fatal(row)
	}
	row[2] = 12
	if menuPadding(0x2c, ptr(&row)) {
		t.Fatal("exit row changed")
	}
}

func TestDataPath(t *testing.T) {
	old := home
	defer func() { home = old }()
	home = t.TempDir()
	if configPath() != filepath.Join(home, "ComfyLauncher", "launcher.json") {
		t.Fatal(configPath())
	}
}
