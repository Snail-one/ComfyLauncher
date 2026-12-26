package desktop

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

const dialogClass = "ComfyLauncher.Confirm"

var dialogRegistered bool
var modal *prompt

type prompt struct {
	offerRetry, retried                      bool
	retry                                    uintptr
	h, primary, cancel, close, body, heading uintptr
	title, message, action                   string
	danger, notice, done, accepted           bool
	fonts                                    popup
}

func showError(message string) {
	if modal != nil {
		addLine("ERROR  " + message)
		flushLines()
		return
	}
	(&prompt{title: "操作失败", message: message, action: "知道了", notice: true}).run()
}
func confirm(title, message, action string, danger bool) bool {
	return (&prompt{title: title, message: message, action: action, danger: danger}).run()
}
func (d *prompt) create() bool {
	if instance == 0 {
		instance, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	}
	if !dialogRegistered {
		wc := windowClass{proc: windows.NewCallback(promptProc), instance: instance, cursor: call("LoadCursorW", 0, 32512), name: str(dialogClass)}
		wc.size = uint32(unsafe.Sizeof(wc))
		if call("RegisterClassExW", ptr(&wc)) == 0 {
			return false
		}
		dialogRegistered = true
	}
	var pt [2]int32
	call("GetCursorPos", ptr(&pt))
	work := workArea(pt[0], pt[1])
	x, y := (work.l+work.r)/2, (work.t+work.b)/2
	d.h = call("CreateWindowExW", 0x88, str(dialogClass), str(d.title), 0x82000000, uintptr(x), uintptr(y), 1, 1, hwnd, 0, instance, 0)
	if d.h == 0 {
		return false
	}
	d.fonts.scale = max(96, int(call("GetDpiForWindow", d.h)))
	d.fonts.initFonts()
	u := d.fonts.size
	d.heading = ink("CreateFontW", uintptr(-u(18)), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, str("Microsoft YaHei UI"))
	width := min(u(428), work.r-work.l-u(16))
	dc := call("GetDC", d.h)
	old := ink("SelectObject", dc, d.fonts.normal)
	measure := rect{r: width - u(52)}
	call("DrawTextW", dc, str(d.message), ^uintptr(0), ptr(&measure), 0xc10)
	ink("SelectObject", dc, old)
	call("ReleaseDC", d.h, dc)
	height := min(work.b-work.t-u(12), u(148)+min(u(192), max(u(50), measure.b+u(12))))
	call("SetWindowPos", d.h, 0, uintptr(x-width/2), uintptr(y-height/2), uintptr(width), uintptr(height), 0x14)
	roundWindow(d.h, uintptr(width), uintptr(height), uintptr(u(24)))
	create := func(class, text string, style, id uintptr, left, top, w, h int32) uintptr {
		child := call("CreateWindowExW", 0, str(class), str(text), style|0x50000000, uintptr(left), uintptr(top), uintptr(w), uintptr(h), d.h, id, instance, 0)
		send(child, 48, d.fonts.normal, 0)
		return child
	}
	d.body = create("EDIT", d.message, 0x0804, 4, u(24), u(64), width-u(48), height-u(148))
	if send(d.body, 186, 0, 0)*uintptr(u(20)) > uintptr(height-u(148)) {
		call("ShowScrollBar", d.body, 1, 1)
	}
	d.primary = create("BUTTON", d.action, 0x1000b, 1, width-u(138), height-u(56), u(114), u(36))
	if !d.notice {
		left := width - u(234)
		if d.offerRetry {
			d.retry = create("BUTTON", "重试", 0x1000b, 5, left, height-u(56), u(86), u(36))
			left -= u(96)
		}
		d.cancel = create("BUTTON", "取消", 0x1000b, 2, left, height-u(56), u(86), u(36))
	}
	d.close = create("BUTTON", "关闭", 11, 3, width-u(48), u(14), u(32), u(32))
	return d.primary != 0 && d.body != 0 && (d.notice || d.cancel != 0)
}
func (d *prompt) run() bool {
	if modal != nil {
		return false
	}
	modal = d
	defer func() {
		if d.h != 0 {
			call("DestroyWindow", d.h)
			d.fonts.releaseFonts()
			ink("DeleteObject", d.heading)
		}
		modal = nil
	}()
	if !d.create() {
		flags := uintptr(0x134)
		if d.notice {
			flags = 16
		}
		return call("MessageBoxW", hwnd, str(d.message), str(d.title), flags) == 6
	}
	if hwnd != 0 {
		call("EnableWindow", hwnd, 0)
		defer call("EnableWindow", hwnd, 1)
	}
	call("ShowWindow", d.h, 5)
	call("SetForegroundWindow", d.h)
	focus := d.cancel
	if d.notice {
		focus = d.primary
	}
	call("SetFocus", focus)
	// Keep draining service events while the owner is disabled.
	base := len(roots)
	var msg message
	for !d.done {
		clear(roots[base:])
		roots = roots[:base]
		n := int32(call("GetMessageW", ptr(&msg), 0, 0, 0))
		if n <= 0 {
			if n == 0 {
				call("PostQuitMessage", msg.wp)
			}
			return false
		}
		if msg.id == 256 && (msg.hwnd == d.h || call("IsChild", d.h, msg.hwnd) != 0) {
			switch msg.wp {
			case 27:
				return false
			case 13:
				focus := call("GetFocus")
				d.retried = d.retry != 0 && focus == d.retry
				return focus == d.primary
			case 9, 37, 39:
				if d.retry != 0 {
					buttons := []uintptr{d.cancel, d.retry, d.primary}
					step := 1
					if msg.wp == 37 || (msg.wp == 9 && call("GetKeyState", 16)&0x8000 != 0) {
						step = 2
					}
					for i, b := range buttons {
						if call("GetFocus") == b {
							call("SetFocus", buttons[(i+step)%3])
							break
						}
					}
				} else if !d.notice && call("GetFocus") == d.primary {
					call("SetFocus", d.cancel)
				} else {
					call("SetFocus", d.primary)
				}
				continue
			}
		}
		call("TranslateMessage", ptr(&msg))
		call("DispatchMessageW", ptr(&msg))
	}
	return d.accepted
}
func (d *prompt) paint() {
	var ps [96]byte
	dc := call("BeginPaint", d.h, ptr(&ps[0]))
	defer call("EndPaint", d.h, ptr(&ps[0]))
	var r rect
	call("GetClientRect", d.h, ptr(&r))
	fill(dc, r, surface)
	u := d.fonts.size
	glyph, color := "\ue895", uintptr(accent)
	if d.danger {
		glyph, color = "\ue7ba", 0x64bcff
	}
	if d.notice {
		glyph, color = "\ue783", 0x8080ff
	}
	badge := rect{u(23), u(16), u(55), u(48)}
	rounded(dc, badge, field)
	label(dc, badge, d.fonts.symbol, color, glyph, 1)
	label(dc, rect{u(67), u(12), r.r - u(52), u(52)}, d.heading, light, d.title, 0)
	fill(dc, rect{0, r.b - u(74), r.r, r.b - u(74) + 1}, 0x383232)
}
func (d *prompt) drawButton(id, data uintptr) {
	var row struct {
		kind, control, item, action, state uint32
		handle, dc                         uintptr
		r                                  rect
	}
	copyMemory.Call(ptr(&row), data, unsafe.Sizeof(row))
	dc, r := row.dc, row.r
	fill(dc, r, surface)
	bg, fg, f, text := uintptr(field), uintptr(light), d.fonts.normal, "取消"
	switch id {
	case 1:
		text = d.action
		bg = 0xf3ad72
		fg = 0x231910
		if d.danger {
			bg = 0x7872fa
			fg = 0x161237
		}
	case 5:
		text = "重试"
	case 3:
		bg = surface
		fg = muted
		f = d.fonts.symbol
		text = "\ue711"
	}
	if row.state&16 != 0 {
		rounded(dc, r, accent)
		margin := d.fonts.size(2)
		r = rect{r.l + margin, r.t + margin, r.r - margin, r.b - margin}
	}
	if row.state&1 != 0 {
		bg = 0x55443a
		fg = light
	}
	rounded(dc, r, bg)
	label(dc, r, f, fg, text, 1)
}
func promptProc(h, m, w, l uintptr) uintptr {
	d := modal
	if d == nil || d.h != h {
		return call("DefWindowProcW", h, m, w, l)
	}
	switch m {
	case 15:
		d.paint()
	case 20:
		return 1
	case 16:
		d.done = true
	case 0x138, 0x133:
		ink("SetTextColor", w, 0xd7d3d1)
		ink("SetBkColor", w, surface)
		return brush(surface)
	case 0x2b:
		d.drawButton(w, l)
		return 1
	case 273:
		if w == 5 && d.retry != 0 {
			d.retried = true
			d.done = true
		}
		if w >= 1 && w <= 3 {
			d.accepted = w == 1
			d.done = true
		}
	default:
		return call("DefWindowProcW", h, m, w, l)
	}
	return 0
}
