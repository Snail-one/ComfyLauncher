package desktop

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

const popupClass = "ComfyLauncher.Popup"

var registered bool

func resetPollTimer() {
	call("KillTimer", hwnd, 2)
	if interval := pollInterval(); interval != 0 {
		call("SetTimer", hwnd, 2, interval, 0)
	}
}

func refreshHeader() {
	if p := activeMenu; p != nil && p.handle != 0 {
		r := p.rowRect(0)
		call("InvalidateRect", p.handle, ptr(&r), 0)
	}
}

func (p *popup) rowRect(i int) rect {
	var y int32
	for _, r := range p.rows[:i] {
		y += p.size(r.height)
	}
	return rect{0, y, p.bounds.r - p.bounds.l, y + p.size(p.rows[i].height)}
}

func (p *popup) index(y int32) int {
	if y < 0 {
		return -1
	}
	for i, r := range p.rows {
		y -= p.size(r.height)
		if y < 0 {
			if r.disabled {
				return -1
			}
			return i
		}
	}
	return -1
}

func workArea(x, y int32) rect {
	point := uintptr(uint32(x)) | uintptr(uint32(y))<<32
	mon := call("MonitorFromPoint", point, 2)
	var mi struct {
		size          uint32
		monitor, work rect
		flags         uint32
	}
	mi.size = uint32(unsafe.Sizeof(mi))
	if call("GetMonitorInfoW", mon, ptr(&mi)) == 0 {
		return rect{0, 0, int32(call("GetSystemMetrics", 0)), int32(call("GetSystemMetrics", 1))}
	}
	return mi.work
}

func (p *popup) position(x, y int32, work rect, parent *popup) {
	w := p.size(292)
	h := p.rowRect(len(p.rows) - 1).b
	if parent == nil {
		if x+w > work.r {
			x -= w
		}
		if y+h > work.b && y-work.t > work.b-y {
			y -= h
		}
	} else {
		w = p.size(234)
		x = parent.bounds.r
		if parent.childLeft {
			x = parent.bounds.l - w
		}
	}
	x = max(work.l, min(x, work.r-w))
	y = max(work.t, min(y, work.b-h))
	p.bounds = rect{x, y, x + w, y + h}
	p.childLeft = work.r-p.bounds.r < p.size(234) && p.bounds.l-work.l > work.r-p.bounds.r
}

func menu() {
	if activeMenu != nil {
		closePopup()
		return
	}
	if !registered {
		wc := windowClass{proc: windows.NewCallback(popupProc), instance: instance, cursor: call("LoadCursorW", 0, 32512), name: str(popupClass)}
		wc.size = uint32(unsafe.Sizeof(wc))
		if call("RegisterClassExW", ptr(&wc)) == 0 {
			showError("无法注册菜单窗口")
			return
		}
		registered = true
	}
	var pt [2]int32
	call("GetCursorPos", ptr(&pt))
	area := workArea(pt[0], pt[1])
	p := &popup{scale: int(taskbarDPI()), rows: menuRows(), hot: -1}
	// Keep all actions reachable even on short screens at large scaling factors.
	height := p.rowRect(len(p.rows) - 1).b
	if height > area.b-area.t {
		p.scale = max(48, int(int32(p.scale)*(area.b-area.t-10)/height))
	}
	p.initFonts()
	activeMenu = p
	p.position(pt[0], pt[1], area, nil)
	if !p.create(nil) {
		closePopup()
		showError("无法打开菜单")
		return
	}
	resetPollTimer()
	if model := p.rows[0].model; model != "" && activeMenu == p {
		p.stopGPU = make(chan struct{})
		go p.monitorGPU(model)
	}
	poll()
}

func (p *popup) create(parent *popup) bool {
	b := p.bounds
	w, h := uintptr(b.r-b.l), uintptr(b.b-b.t)
	style, owner, showCmd := uintptr(0x88), uintptr(0), uintptr(5)
	if parent != nil {
		style |= 0x08000000
		owner = parent.handle
		showCmd = 4
	}
	p.handle = call("CreateWindowExW", style, str(popupClass), str("ComfyUI"), 0x80000000, uintptr(b.l), uintptr(b.t), w, h, owner, 0, instance, 0)
	if p.handle == 0 {
		return false
	}
	roundWindow(p.handle, w, h, uintptr(p.size(24)))
	call("ShowWindow", p.handle, showCmd)
	if parent == nil {
		call("SetForegroundWindow", p.handle)
		call("SetFocus", p.handle)
	}
	return true
}

func (p *popup) closeChild() {
	if p.child != nil {
		c := p.child
		p.child = nil
		p.keyboardChild = false
		call("DestroyWindow", c.handle)
	}
}

func closePopup() {
	p := activeMenu
	if p == nil {
		return
	}
	activeMenu = nil
	if p.stopGPU != nil {
		close(p.stopGPU)
	}
	p.closeChild()
	if p.handle != 0 {
		call("DestroyWindow", p.handle)
	}
	p.releaseFonts()
	resetPollTimer()
}

func (p *popup) hover(i int) {
	if p.hot == i {
		return
	}
	p.closeChild()
	p.hot = i
	call("InvalidateRect", p.handle, 0, 0)
}

func (p *popup) expand() {
	if p.hot < 0 || p.child != nil || len(p.rows[p.hot].children) == 0 {
		return
	}
	child := &popup{scale: p.scale, normal: p.normal, small: p.small, symbol: p.symbol, title: p.title, hot: -1}
	child.rows = append([]menuRow{gap(8)}, p.rows[p.hot].children...)
	child.rows = append(child.rows, gap(8))
	y := p.bounds.t + p.rowRect(p.hot).t - p.size(8)
	child.position(p.bounds.l, y, workArea(p.bounds.l, p.bounds.t), p)
	p.child = child
	if !child.create(p) {
		p.child = nil
	}
}

func (p *popup) step(dir int) {
	n := len(p.rows)
	i := p.hot
	for k := 0; k < n; k++ {
		i = (i + dir + n) % n
		if !p.rows[i].disabled {
			p.hover(i)
			return
		}
	}
}

func (p *popup) choose() {
	if p.hot < 0 {
		return
	}
	row := p.rows[p.hot]
	if row.disabled {
		return
	}
	if len(row.children) > 0 {
		p.expand()
		if p.child != nil {
			p.keyboardChild = true
			p.child.step(1)
		}
		return
	}
	closePopup()
	handleMenu(row.id)
}

func (p *popup) key(k uintptr) {
	target := p
	if p.keyboardChild && p.child != nil {
		target = p.child
	}
	if p.childLeft && (k == 37 || k == 39) {
		k = 76 - k
	}
	switch k {
	case 27, 37:
		if p.child != nil {
			p.closeChild()
		} else {
			closePopup()
		}
	case 38:
		target.step(-1)
	case 40:
		target.step(1)
	case 39:
		if target == p && p.hot >= 0 && len(p.rows[p.hot].children) > 0 {
			p.choose()
		}
	case 13, 32:
		target.choose()
	}
}

func (p *popup) draw() {
	var ps struct {
		dc    uintptr
		erase int32
		dirty rect
		rest  [64]byte
	}
	dc := call("BeginPaint", p.handle, ptr(&ps))
	defer call("EndPaint", p.handle, ptr(&ps))
	w, h := uintptr(p.bounds.r-p.bounds.l), uintptr(p.bounds.b-p.bounds.t)
	mem := ink("CreateCompatibleDC", dc)
	defer ink("DeleteDC", mem)
	bmp := ink("CreateCompatibleBitmap", dc, w, h)
	defer ink("DeleteObject", bmp)
	old := ink("SelectObject", mem, bmp)
	defer ink("SelectObject", mem, old)
	for i, row := range p.rows {
		r := p.rowRect(i)
		if r.b <= ps.dirty.t || r.t >= ps.dirty.b {
			continue
		}
		d := drawItem{dc: mem, r: r}
		if i == p.hot {
			d.state = 1
		}
		p.paint(d, row)
	}
	// BeginPaint clips the blit to the dirty region.
	ink("BitBlt", dc, 0, 0, w, h, mem, 0, 0, 0xcc0020)
}

func popupProc(h, m, w, l uintptr) uintptr {
	p := activeMenu
	if p != nil && p.child != nil && p.child.handle == h {
		p = p.child
	}
	if p == nil || p.handle != h {
		return call("DefWindowProcW", h, m, w, l)
	}
	switch m {
	case 15:
		p.draw()
	case 20:
		return 1
	case 6: // WM_ACTIVATE
		if w&0xffff == 0 && p == activeMenu {
			closePopup()
		}
	case 16:
		closePopup()
	case 0x21:
		if p != activeMenu {
			return 3
		}
		return 1
	case 0x100:
		activeMenu.key(w)
	case 0x200:
		i := p.index(int32(int16(l >> 16)))
		if i != p.hot {
			p.hover(i)
			call("KillTimer", h, 3)
			if i >= 0 && len(p.rows[i].children) > 0 {
				call("SetTimer", h, 3, 160, 0)
			}
		}
	case 275:
		if w == 3 {
			call("KillTimer", h, 3)
			p.expand()
		}
	case 0x202:
		p.hover(p.index(int32(int16(l >> 16))))
		p.choose()
	default:
		return call("DefWindowProcW", h, m, w, l)
	}
	return 0
}

func roundWindow(handle, w, h, diameter uintptr) {
	// WS_POPUP without a caption or non-client border. The system owns the
	// clipping region after SetWindowRgn succeeds.

	region := ink("CreateRoundRectRgn", 0, 0, w+1, h+1, diameter, diameter)
	if region != 0 && call("SetWindowRgn", handle, region, 0) == 0 {
		ink("DeleteObject", region)
	}
	border := uint32(0xfffffffe)
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(handle, 34, ptr(&border), 4)
}
