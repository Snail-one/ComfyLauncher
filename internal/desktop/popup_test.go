package desktop

import (
	"golang.org/x/sys/windows"
	"os"
	"runtime"
	"testing"
)

func TestPopupLayout(t *testing.T) {
	prev := state
	defer func() { state = prev; activeMenu = nil }()
	state = "未启动"
	if pollInterval() != 0 {
		t.Fatal("idle")
	}
	state = "正在启动"
	if pollInterval() != 1000 {
		t.Fatal("starting")
	}
	state = "外部运行"
	if pollInterval() != 10000 {
		t.Fatal("background")
	}
	state = "运行中"
	if pollInterval() != 0 {
		t.Fatal("owned process should not poll in background")
	}
	for _, scale := range []int{96, 120, 144, 192, 288, 384} {
		p := &popup{scale: scale, rows: menuRows(), hot: -1}
		activeMenu = p
		if pollInterval() != 1000 {
			t.Fatal("menu")
		}
		work := rect{-3840, 0, 0, 2160}
		p.position(-3800, 20, work, nil)
		if p.bounds.l != -3800 || p.bounds.t != 20 || p.childLeft {
			t.Fatal("top left", p.bounds)
		}
		p.position(-1, 2159, work, nil)
		if !p.childLeft || p.bounds.r != -1 || p.bounds.b != 2159 {
			t.Fatal("bottom right", p.bounds)
		}
		if p.bounds.r > work.r || p.bounds.b > work.b || p.bounds.t < work.t {
			t.Fatal(p.bounds)
		}
		for i, row := range p.rows {
			r := p.rowRect(i)
			idx := p.index((r.t + r.b) / 2)
			if row.disabled && idx != -1 || !row.disabled && idx != i {
				t.Fatal(scale, i)
			}
			if row.id == 30 {
				child := popup{rows: row.children, scale: scale}
				child.position(p.bounds.l, p.bounds.t+r.t, work, p)
				if child.bounds.r != p.bounds.l || child.bounds.b > work.b {
					t.Fatal(child.bounds)
				}
			}
		}
		if p.rows[len(p.rows)-1].height != 8 {
			t.Fatal("padding")
		}
	}
}

func TestPopupDesktop(t *testing.T) {
	if os.Getenv("COMFY_POPUP_TEST") != "1" {
		t.Skip("requires interactive desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	hwnd = call("CreateWindowExW", 0, str("STATIC"), str("Menu test"), 0, 0, 0, 1, 1, 0, 0, instance, 0)
	defer call("DestroyWindow", hwnd)
	state = "运行中"
	owned = true
	busy = true
	probing = true
	defer func() { owned = false; busy = false; probing = false; state = "未启动" }()
	menu()
	defer closePopup()
	p := activeMenu
	if p == nil {
		t.Fatal("missing menu")
	}
	check := func(h uintptr) {
		call("UpdateWindow", h)
		r := ink("CreateRectRgn", 0, 0, 0, 0)
		defer ink("DeleteObject", r)
		if call("GetWindowRgn", h, r) == 0 || ink("PtInRegion", r, 0, 0) != 0 || ink("PtInRegion", r, 35, 35) == 0 {
			t.Fatal("corner")
		}
	}
	check(p.handle)
	for i, r := range p.rows {
		if r.id == 30 {
			p.hover(i)
			if p.childLeft {
				p.key(37)
			} else {
				p.key(39)
			}
		}
	}
	if p.child == nil {
		t.Fatal("submenu")
	}
	check(p.child.handle)
	call("UpdateWindow", p.handle)
	refreshHeader()
	var dirty rect
	if call("GetUpdateRect", p.handle, ptr(&dirty), 0) == 0 || dirty.b != p.rowRect(0).b {
		t.Fatal(dirty)
	}
	call("UpdateWindow", p.handle)
	p.key(27)
	if p.child != nil {
		t.Fatal("escape")
	}
	p.key(27)
	if activeMenu != nil {
		t.Fatal("close")
	}
}
