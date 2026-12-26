package desktop

import (
	"fmt"
	"golang.org/x/sys/windows"
	"unsafe"
)

const (
	surface = 0x1b1818
	field   = 0x302b2b
	muted   = 0xb4acaa
	light   = 0xf5f4f4
	accent  = 0xffba81
)

type rect struct{ l, t, r, b int32 }

var tools = [9]string{"下一个", "自动滚动", "复制", "清空", "服务日志", "全部", "信息", "警告", "错误"}
var glyphs = [5]string{"\ue70d", "\ue74b", "\ue8c8", "\ue74d", "\ue8a5"}
var smallFont, symbolFont uintptr
var topY, fieldWidth, fieldY int
var brushes = map[uintptr]uintptr{}
var inks = map[string]*windows.LazyProc{}

func ink(name string, args ...uintptr) uintptr {
	p := inks[name]
	if p == nil {
		p = gdi.NewProc(name)
		inks[name] = p
	}
	r, _, _ := p.Call(args...)
	return r
}

func brush(c uintptr) uintptr {
	if brushes[c] == 0 {
		brushes[c] = ink("CreateSolidBrush", c)
	}
	return brushes[c]
}

func setPanelFonts() {
	for _, h := range []uintptr{smallFont, symbolFont} {
		if h != 0 {
			ink("DeleteObject", h)
		}
	}
	smallFont = ink("CreateFontW", 0-px(13), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, str("Microsoft YaHei UI"))
	symbolFont = ink("CreateFontW", 0-px(14), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, str("Segoe MDL2 Assets"))
}

func box(x, y, w, h int) rect {
	return rect{int32(px(x)), int32(px(y)), int32(px(x + w)), int32(px(y + h))}
}

func fill(dc uintptr, r rect, c uintptr) { call("FillRect", dc, ptr(&r), brush(c)) }

func rounded(dc uintptr, r rect, c uintptr) {
	roundedWithDiameter(dc, r, c, px(10))
}

func roundedWithDiameter(dc uintptr, r rect, c, diameter uintptr) {
	pen := ink("SelectObject", dc, ink("GetStockObject", 8))
	old := ink("SelectObject", dc, brush(c))
	ink("RoundRect", dc, uintptr(r.l), uintptr(r.t), uintptr(r.r), uintptr(r.b), diameter, diameter)
	ink("SelectObject", dc, old)
	ink("SelectObject", dc, pen)
}

func label(dc uintptr, r rect, f, c uintptr, text string, align uintptr) {
	old := ink("SelectObject", dc, f)
	ink("SetTextColor", dc, c)
	ink("SetBkMode", dc, 1)
	call("DrawTextW", dc, str(text), ^uintptr(0), ptr(&r), 0x8824|align)
	ink("SelectObject", dc, old)
}

func repaint() {
	if edit == 0 {
		return
	}
	call("InvalidateRect", hwnd, 0, 0)
	for _, h := range controls {
		call("InvalidateRect", h, 0, 0)
	}
}

func paintButton(i int, data uintptr) {
	var d struct {
		kind, id, item, act, state uint32
		h, dc                      uintptr
		r                          rect
		param                      uintptr
	}
	copyMemory.Call(ptr(&d), data, unsafe.Sizeof(d))
	dc, r := d.dc, d.r
	fill(dc, r, surface)
	color := uintptr(muted)
	selected := i == 1 && follow || i >= 5 && i == filter+5
	if d.state&1 != 0 {
		rounded(dc, r, 0x514639)
		color = light
	} else if selected {
		rounded(dc, r, 0x493324)
		color = accent
	} else if d.state&16 != 0 {
		rounded(dc, r, field)
		color = light
	}
	if i < 5 {
		ic := r
		ic.r = int32(px(27))
		label(dc, ic, symbolFont, color, glyphs[i], 1)
		r.l += int32(px(23))
		label(dc, r, smallFont, color, tools[i], 0)
	} else {
		label(dc, r, font, color, tools[i], 1)
	}
}

func paintPanel() {
	var ps [96]byte
	dc := call("BeginPaint", hwnd, ptr(&ps[0]))
	defer call("EndPaint", hwnd, ptr(&ps[0]))
	var r rect
	call("GetClientRect", hwnd, ptr(&r))
	w, h := int(r.r)*96/dpi, int(r.b)*96/dpi
	fill(dc, r, surface)
	fill(dc, box(0, topY-10, w, 1), 0x373131)
	rounded(dc, box(fieldX, fieldY, fieldWidth, 32), field)
	label(dc, box(fieldX+1, fieldY, 32, 32), symbolFont, muted, "\ue721", 1)

	fill(dc, box(0, h-33, w, 34), 0x242020)
	fill(dc, box(0, h-33, w, 1), 0x383232)
	label(dc, box(16, h-32, 108, 31), smallFont, light, fmt.Sprintf("%d 条日志", len(lines)), 0)
	if w >= 425 && (!noMatch || w > 555) {
		label(dc, box(120, h-32, 93, 31), smallFont, accent, fmt.Sprintf("信息  %d", counts[1]+counts[4]), 0)
		label(dc, box(220, h-32, 83, 31), smallFont, 0x5fbeff, fmt.Sprintf("警告  %d", counts[2]), 0)
		label(dc, box(310, h-32, 90, 31), smallFont, 0x8477ff, fmt.Sprintf("错误  %d", counts[3]), 0)
	}
	if noMatch {
		label(dc, box(w-145, h-32, 128, 31), smallFont, 0x8881ff, "未找到匹配项", 2)
	} else if w > 620 {
		label(dc, box(w-224, h-32, 208, 31), smallFont, muted, state+"    ·    UTF-8", 2)
	}
}

func layout() {
	var r rect
	call("GetClientRect", hwnd, ptr(&r))
	w, h := int(r.r)*96/dpi, int(r.b)*96/dpi
	move := func(ctrl uintptr, x, y, a, b int) {
		call("MoveWindow", ctrl, px(x), px(y), px(max(1, a)), px(max(1, b)), 1)
	}
	compact := w < 815
	fieldY = 12
	left := 16
	if compact {
		fieldY = 52
	}
	for i := 5; i < 9; i++ {
		move(controls[i], left, 13, 56, 30)
		left += 60
	}
	fieldWidth = w - 16 - 16 - 76 - 324
	if !compact {
		fieldWidth -= 252
	}
	if w < 548 {
		fieldWidth = w - 108
	}
	fieldWidth = max(110, fieldWidth)
	x := 16
	if !compact {
		x = 268
	}
	fieldX = x
	move(search, x+32, fieldY+6, fieldWidth-39, 21)
	x += fieldWidth + 4
	move(controls[0], x, fieldY+1, 72, 30)
	x += 76
	y := fieldY + 1
	if w < 548 {
		x = 16
		y += 40
	}
	for i, a := range []int{94, 65, 65, 91} {
		move(controls[i+1], x, y, a, 30)
		x += a + 3
	}
	topY = y + 51
	move(edit, 16, topY, w-32, h-topY-43)
	repaint()
}

var fieldX int

func buildControls() {
	if edit != 0 {
		return
	}
	search = child("EDIT", "", 0x80, 100)
	send(search, 0x1501, 1, str("搜索日志   Ctrl+F"))
	for i, t := range tools {
		controls[i] = child("BUTTON", t, 11, uintptr(101+i))
	}
	edit = child("RICHEDIT50W", "", 0x3031c4, 200)
	send(edit, 0x443, 0, surface)
	send(edit, 0x435, 0, 64000000)
	on := uint32(1)
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(hwnd, 20, ptr(&on), 4)
	windows.NewLazySystemDLL("uxtheme.dll").NewProc("SetWindowTheme").Call(edit, str("DarkMode_Explorer"), 0)
	layout()
	renderAll()
}
