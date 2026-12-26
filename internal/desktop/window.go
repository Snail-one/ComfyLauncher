package desktop

import (
	"golang.org/x/sys/windows"
	"runtime"
	"unsafe"
)

func dispatch(h, m, w, l uintptr) uintptr {
	switch m {
	case 36:
		// MINMAXINFO.ptMinTrackSize
		minSize := [2]int32{int32(px(390)), int32(px(320))}
		copyMemory.Call(l+24, ptr(&minSize), 8)
		return 0
	case 15:
		if edit != 0 {
			paintPanel()
			return 0
		}
		return call("DefWindowProcW", h, m, w, l)
	case 20:
		return 1
	case 0x133:
		if l == search {
			ink("SetTextColor", w, 0xf4f4f5)
			ink("SetBkColor", w, field)
			return brush(field)
		}
		return call("DefWindowProcW", h, m, w, l)
	case 0x02e0:
		resizeForDPI(h, w, l)
	case 0x7e, 0x1a:
		if hwnd != 0 {
			refresh()
		}
	case 16:
		hide()
	case 5:
		if edit != 0 && w != 1 {
			layout()
		}
	case 0x2c, 0x2b: // WM_MEASUREITEM, WM_DRAWITEM
		if m == 0x2b && w >= 101 && w <= 109 {
			paintButton(int(w)-101, l)
			return 1
		}
		if w == 0 && l != 0 && menuPadding(m, l) {
			return 1
		}
		return call("DefWindowProcW", h, m, w, l)
	case 273:
		if w == 100|0x300<<16 {
			noMatch = false
			repaint()
		}
		if w>>16 == 0 {
			button(w & 65535)
		}
	case trayMsg:
		switch l {
		case 0x202:
			if state == "运行中" || state == "外部运行" {
				open(url)
			} else if busy {
				show()
			} else {
				launch("start")
			}
		case 0x205:
			menu()
		}
	case 275:
		tick++
		for i := 0; i < 80; i++ {
			select {
			case fn := <-events:
				fn()
			default:
				i = 80
			}
		}
		flushLines()
		if tick%25 == 0 {
			poll()
		}
	case taskbar:
		tray(0)
	case mutexMsg:
		launch("start")
	default:
		return call("DefWindowProcW", h, m, w, l)
	}
	return 0
}

func Run() {
	runtime.LockOSThread()
	call("SetProcessDpiAwarenessContext", ^uintptr(3))
	call("SetThreadDpiAwarenessContext", ^uintptr(3))
	mutexMsg = call("RegisterWindowMessageW", str(app+".Activate"))
	lock, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr("Local\\"+app))
	if err == windows.ERROR_ALREADY_EXISTS {
		h := call("FindWindowW", str(app), 0)
		if h != 0 {
			call("PostMessageW", h, mutexMsg, 0, 0)
		}
		return
	}
	if err != nil {
		dialog(err.Error(), 16)
		return
	}
	defer windows.CloseHandle(lock)
	if err = setup(); err != nil {
		dialog(err.Error(), 16)
		return
	}

	if err = rich.Load(); err != nil {
		dialog(err.Error(), 16)
		return
	}
	taskbar = call("RegisterWindowMessageW", str("TaskbarCreated"))
	instance, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	setDPI(int(call("GetDpiForSystem")))
	name := windows.StringToUTF16Ptr(app)
	wc := windowClass{proc: windows.NewCallback(dispatch), instance: instance, cursor: call("LoadCursorW", 0, 32512), brush: 16, name: ptr(name)}
	wc.size = uint32(unsafe.Sizeof(wc))
	if call("RegisterClassExW", ptr(&wc)) == 0 {
		dialog("窗口类初始化失败", 16)
		return
	}
	hwnd = call("CreateWindowExW", 0, ptr(name), str("ComfyLauncher"), 0x2cf0000, 0x80000000, 0, min(px(960), call("GetSystemMetrics", 0)*9/10), min(px(600), call("GetSystemMetrics", 1)*9/10), 0, 0, instance, 0)
	if hwnd == 0 || !tray(0) {
		dialog("无法创建托盘图标", 16)
		return
	}
	setDPI(int(call("GetDpiForWindow", hwnd)))
	windowIcons()
	call("SetTimer", hwnd, 1, 80, 0)
	report("启动器已就绪 · " + home + " · " + url)
	if cfg.AutoStart {
		launch("start")
	} else {
		launch("detect")
	}
	var msg message
	for int32(call("GetMessageW", ptr(&msg), 0, 0, 0)) > 0 {
		if !shortcut(msg) {
			call("TranslateMessage", ptr(&msg))
			call("DispatchMessageW", ptr(&msg))
		}
		clear(roots)
		roots = roots[:0]
	}
}
