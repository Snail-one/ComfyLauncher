package desktop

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
