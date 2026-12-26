package main

import (
	"fmt"

	"golang.org/x/sys/windows"
	"strings"
	"unicode/utf16"
	"unsafe"
)

var user = windows.NewLazySystemDLL("user32.dll")
var shell = windows.NewLazySystemDLL("shell32.dll")
var gdi = windows.NewLazySystemDLL("gdi32.dll")
var rich = windows.NewLazySystemDLL("msftedit.dll")
var procs = map[string]*windows.LazyProc{}

func call(name string, args ...uintptr) uintptr {
	p := procs[name]
	if p == nil {
		p = user.NewProc(name)
		procs[name] = p
	}
	r, _, _ := p.Call(args...)
	return r
}

// Keep converted pointers live through nested Win32 calls on the UI thread.
var roots []any

func ptr[T any](p *T) uintptr { roots = append(roots, p); return uintptr(unsafe.Pointer(p)) }
func str(s string) uintptr    { return ptr(windows.StringToUTF16Ptr(strings.ReplaceAll(s, "\x00", " "))) }

type windowClass struct {
	size, style                                      uint32
	proc                                             uintptr
	clsExtra, wndExtra                               int32
	instance, icon, cursor, brush, menu, name, small uintptr
}
type message struct {
	hwnd    uintptr
	id      uint32
	wp, lp  uintptr
	time    uint32
	x, y    int32
	private uint32
}
type notify struct {
	size           uint32
	hwnd           uintptr
	id, flags, msg uint32
	icon           uintptr
	tip            [128]uint16
	state, mask    uint32
	info           [256]uint16
	version        uint32
	title          [64]uint16
	infoFlags      uint32
	guid           [16]byte
	balloon        uintptr
}

var note notify
var hwnd, instance, taskbar, edit, search, font, mutexMsg uintptr
var controls [9]uintptr
var lines []string
var icons = map[uintptr]uintptr{}
var tick int

const trayMsg = 0x8051
const app = "ComfyLauncher.Local.v1"

func send(h, m, w, l uintptr) uintptr { return call("SendMessageW", h, m, w, l) }
func dialog(s string, flags uintptr) uintptr {
	return call("MessageBoxW", hwnd, str(s), str("ComfyLauncher"), flags|0x10000)
}
func confirm(s string) bool { return dialog(s, 0x134) == 6 }
func open(path string) {
	n, _, _ := shell.NewProc("ShellExecuteW").Call(hwnd, str("open"), str(path), 0, 0, 1)
	if n <= 32 {
		dialog("无法打开 "+path, 16)
	}
}
func settings() {
	if e := windows.ShellExecute(windows.Handle(hwnd), windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr("notepad.exe"), windows.StringToUTF16Ptr(`"`+configPath()+`"`), nil, 1); e != nil {
		dialog(e.Error(), 16)
	}
}
func tray(action uintptr) bool {
	note = notify{size: uint32(unsafe.Sizeof(note)), hwnd: hwnd, id: 1, flags: 7, msg: trayMsg, icon: icon(call("GetSystemMetricsForDpi", 49, taskbarDPI()))}
	hint := "左键启动服务"
	if busy {
		hint = "左键查看实时日志"
	}
	if state == "运行中" || state == "外部运行" {
		hint = "左键打开网页"
	}
	copy(note.tip[:127], utf16.Encode([]rune("ComfyUI  ·  "+state+"\n"+url+"\n"+hint+"   |   右键管理")))
	n, _, _ := shell.NewProc("Shell_NotifyIconW").Call(action, ptr(&note))
	return n != 0
}
func refresh() {
	if !tray(1) {
		tray(0)
	}
	call("SetWindowTextW", hwnd, str("实时日志    ·    "+state+"    ·    "+url))
	windowIcons()
	repaint()
}
func menu() {
	m := call("CreatePopupMenu")
	defer call("DestroyMenu", m)
	item := func(id uintptr, label string, enabled bool) {
		var flags uintptr
		if !enabled {
			flags = 3
		}
		if label == "" {
			flags = 0x800
		}
		call("AppendMenuW", m, flags, id, str(label))
	}
	sep := func() { item(0, "", false) }
	idle := !busy && state != "外部运行"
	active := owned && state != "正在停止"
	item(0, fmt.Sprintf("ComfyUI    %s    ·    %d", state, cfg.Port), false)
	sep()
	primary := uintptr(5)
	if state == "运行中" || state == "外部运行" {
		item(1, "打开 ComfyUI", true)
		primary = 1
	} else if idle {
		item(2, "启动 ComfyUI", true)
		primary = 2
	}
	item(5, "实时日志", true)
	call("SetMenuDefaultItem", m, primary, 0)
	if active {
		sep()
		item(4, "重启服务…", true)
		item(3, "停止服务…", true)
	}
	sep()
	item(10, "打开输出目录", true)
	item(8, "打开程序目录", true)
	item(11, "编辑启动配置…", true)
	if idle {
		sep()
		item(6, "预检本地依赖", true)
		item(7, "更新 ComfyUI 和 Manager…", true)
	}
	sep()
	label := "退出启动器"
	if owned {
		label = "停止服务并退出…"
	}
	item(12, label, !busy || active)
	// An inert owner-drawn row leaves space without a separator line.
	call("AppendMenuW", m, 0x100|0x3, 90, 0)
	var pt [2]int32
	call("GetCursorPos", ptr(&pt))
	call("SetForegroundWindow", hwnd)
	id := call("TrackPopupMenu", m, 0x182, uintptr(pt[0]), uintptr(pt[1]), 0, hwnd, 0)
	call("PostMessageW", hwnd, 0, 0, 0)
	switch id {
	case 1:
		open(url)
	case 2:
		launch("start")
	case 3:
		stop(false, false)
	case 4:
		stop(true, false)
	case 5:
		show()
	case 6:
		launch("check")
	case 7:
		if confirm("将执行 git pull --ff-only，并用 uv 安装主程序和 Manager 依赖。继续吗？") {
			launch("update")
		}
	case 8:
		open(home)
	case 10:
		open(rootFile("output"))
	case 11:
		settings()
	case 12:
		if owned {
			stop(false, true)
		} else if !busy {
			quit()
		}
	}
}
func quit() { tray(2); call("PostQuitMessage", 0) }
func child(class, title string, style, id uintptr) uintptr {
	h := call("CreateWindowExW", 0, str(class), str(title), 0x50010000|style, 0, 0, 1, 1, hwnd, id, instance, 0)
	send(h, 48, font, 1)
	return h
}
func show() {
	buildControls()
	cmd := uintptr(5)
	if call("IsIconic", hwnd) != 0 {
		cmd = 9
	}
	call("ShowWindow", hwnd, cmd)
	call("SetForegroundWindow", hwnd)
}
func hide() {
	call("ShowWindow", hwnd, 0)
	for _, c := range controls {
		call("DestroyWindow", c)
	}
	call("DestroyWindow", search)
	call("DestroyWindow", edit)
	edit = 0
}
func button(id uintptr) {
	switch id {
	case 101:
		noMatch = false
		repaint()
		var b [512]uint16
		call("GetWindowTextW", search, ptr(&b), 512)
		if b[0] == 0 {
			return
		}
		follow = false
		repaint()
		var sel [2]int32
		send(edit, 176, ptr(&sel[0]), ptr(&sel[1]))
		f := struct {
			start, end int32
			text       *uint16
			match      [2]int32
		}{sel[1], -1, &b[0], [2]int32{}}
		if int32(send(edit, 0x47c, 1, ptr(&f))) < 0 {
			f.start = 0
			if int32(send(edit, 0x47c, 1, ptr(&f))) < 0 {
				noMatch = true
				repaint()
				return
			}
		}
		send(edit, 177, uintptr(f.match[0]), uintptr(f.match[1]))
		send(edit, 183, 0, 0)
		call("SetFocus", search)
	case 102:
		follow = !follow
		if follow {
			scrollEnd()
		}
		repaint()
	case 106, 107, 108, 109:
		filter = int(id - 106)
		renderAll()
	case 103:
		var sel [2]int32
		send(edit, 176, ptr(&sel[0]), ptr(&sel[1]))
		if sel[0] == sel[1] {
			send(edit, 177, 0, ^uintptr(0))
		}
		send(edit, 0x301, 0, 0)
	case 104:
		lines = nil
		renderAll()
		call("SetWindowTextW", edit, str(""))
	case 105:
		open(rootFile("user\\comfyui.log"))
	}
}
