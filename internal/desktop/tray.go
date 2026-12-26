package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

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

func str(s string) uintptr { return ptr(windows.StringToUTF16Ptr(strings.ReplaceAll(s, "\x00", " "))) }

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

const trayMsg = 0x8051
const app = "ComfyLauncher.Local.v1"

func send(h, m, w, l uintptr) uintptr { return call("SendMessageW", h, m, w, l) }

func open(path string) {
	n, _, _ := shell.NewProc("ShellExecuteW").Call(hwnd, str("open"), str(path), 0, 0, 1)
	if n <= 32 {
		showError("无法打开 " + path)
	}
}

// Pass folders as arguments, never as executable targets. The launcher
// and its configuration directory share the same base name.
func folderCommand(path string) (*exec.Cmd, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("不是文件夹：%s", path)
	}
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return nil, err
	}
	return exec.Command(filepath.Join(dir, "explorer.exe"), path), nil
}

func openFolder(path string) {
	cmd, err := folderCommand(path)
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		showError(err.Error())
		return
	}
	go cmd.Wait()
}

func settings() {
	if e := windows.ShellExecute(windows.Handle(hwnd), windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr("notepad.exe"), windows.StringToUTF16Ptr(`"`+configPath()+`"`), nil, 1); e != nil {
		showError(e.Error())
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
	copy(note.tip[:127], utf16.Encode([]rune("ComfyUI  ·  "+state+"\n"+strings.TrimPrefix(url, "http://")+"\n"+hint+"  ·  右键管理")))
	n, _, _ := shell.NewProc("Shell_NotifyIconW").Call(action, ptr(&note))
	return n != 0
}

func refresh() {
	closePopup()
	resetPollTimer()
	if !tray(1) {
		tray(0)
	}
	call("SetWindowTextW", hwnd, str("实时日志    ·    "+state+"    ·    "+url))
	windowIcons()
	repaint()
}

func handleMenu(id uintptr) {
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
		if confirm("全部更新", "将拉取 ComfyUI 源码，并用 uv 安装主程序和 Manager 的依赖。更新期间请勿退出启动器。", "全部更新", false) {
			launch("update")
		}
	case 8:
		openFolder(home)
	case 9:
		openFolder(rootFile("models"))
	case 10:
		openFolder(rootFile("output"))
	case 11:
		settings()
	case 13:
		openFolder(rootFile("input"))
	case 14:
		openFolder(rootFile(filepath.Join("user", "default", "workflows")))
	case 15:
		openFolder(rootFile("custom_nodes"))
	case 16:
		openFolder(filepath.Dir(configPath()))
	case 17:
		if confirm("更新 ComfyUI", "将拉取最新源码并安装主程序依赖。此操作会更新当前虚拟环境。", "开始更新", false) {
			launch("core")
		}
	case 18:
		if confirm("同步 Manager 依赖", "将按本地 manager_requirements.txt 安装 Manager 及依赖，版本可能发生变化。", "同步依赖", false) {
			launch("manager")
		}
	case 21, 22, 23:
		toggleSetting(id)
	case 12:
		if owned {
			stop(false, true)
		} else if !busy {
			quit()
		}
	}
}

func quit() { tray(2); call("PostQuitMessage", 0) }
