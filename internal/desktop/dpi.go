package desktop

import (
	_ "embed"
	"encoding/binary"
	"golang.org/x/sys/windows"

	"unsafe"
)

var dpi = 96

var copyMemory = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")

func menuPadding(msg, data uintptr) bool {
	// MEASUREITEMSTRUCT and DRAWITEMSTRUCT begin with the same three UINTs.
	var header [3]uint32
	copyMemory.Call(ptr(&header), data, unsafe.Sizeof(header))
	if header[0] != 1 || header[2] != 90 {
		return false
	}
	if msg == 0x2c {
		size := [2]uint32{1, uint32((taskbarDPI()*8 + 48) / 96)}
		copyMemory.Call(data+unsafe.Sizeof(header), ptr(&size), unsafe.Sizeof(size))
	}
	// Leave the native menu background visible.
	return true
}

func px(v int) uintptr { return uintptr((v*dpi + 48) / 96) }

func taskbarDPI() uintptr {
	h := call("FindWindowW", str("Shell_TrayWnd"), 0)
	if h != 0 {
		if v := call("GetDpiForWindow", h); v != 0 {
			return v
		}
	}
	return call("GetDpiForSystem")
}

func setDPI(d int) {
	if d <= 0 {
		return
	}
	dpi = d
	old := font
	font, _, _ = gdi.NewProc("CreateFontW").Call(0-px(15), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, str("Microsoft YaHei UI"))
	setPanelFonts()
	if edit != 0 {
		for _, h := range append(controls[:], search) {
			send(h, 48, font, 1)
		}
		layout()
		renderAll()
	}
	if old != 0 {
		gdi.NewProc("DeleteObject").Call(old)
	}
}

func resizeForDPI(h, w, l uintptr) {
	var r [4]int32
	windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory").Call(ptr(&r), l, unsafe.Sizeof(r))
	setDPI(int(w & 65535))
	call("SetWindowPos", h, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 0x14)
	if hwnd != 0 {
		refresh()
	}
}

func windowIcons() {
	send(hwnd, 128, 0, icon(call("GetSystemMetricsForDpi", 49, uintptr(dpi))))
	send(hwnd, 128, 1, icon(call("GetSystemMetricsForDpi", 11, uintptr(dpi))))
}

//go:generate go run github.com/akavel/rsrc@v0.10.2 -ico assets/comfy.ico -o icon_windows_amd64.syso

// Load the same icon group used by Explorer at the requested DPI.
func icon(size uintptr) uintptr {
	if state == "未启动" {
		return grayIcon(size)
	}
	if h := icons[size]; h != 0 {
		return h
	}
	module := instance
	if module == 0 {
		module, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	}
	h := call("LoadImageW", module, 1, 1, size, size, 0)
	if h == 0 {
		return call("LoadIconW", 0, 32512)
	}
	icons[size] = h
	return h
}

//go:embed assets/comfy.ico
var originalICO []byte

// The bundled ICO contains three uncompressed 32-bit DIBs.
// Preserve alpha and the AND mask while converting RGB to luminance.
func grayIcon(size uintptr) uintptr {
	key := size + 0x10000
	if h := icons[key]; h != 0 {
		return h
	}
	for i := 0; i < int(binary.LittleEndian.Uint16(originalICO[4:])); i++ {
		entry := originalICO[6+16*i:]
		n := int(entry[0])
		if uintptr(n) < size && i+1 < int(binary.LittleEndian.Uint16(originalICO[4:])) {
			continue
		}
		off := binary.LittleEndian.Uint32(entry[12:])
		length := binary.LittleEndian.Uint32(entry[8:])
		data := append([]byte(nil), originalICO[off:off+length]...)
		for p := 40; p < 40+n*n*4; p += 4 {
			v := byte((29*int(data[p]) + 150*int(data[p+1]) + 77*int(data[p+2]) + 128) >> 8)
			data[p], data[p+1], data[p+2] = v, v, v
		}
		h := call("CreateIconFromResourceEx", ptr(&data[0]), uintptr(length), 1, 0x30000, size, size, 0)
		if h != 0 {
			icons[key] = h
			return h
		}
	}
	return call("LoadIconW", 0, 32512)
}
