package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

var follow = true
var filter, pending, removed int
var counts [5]int
var noMatch bool
var levels = []string{"", "INFO", "WARN", "ERROR", "SUCCESS"}

func splitEntry(s string) (string, int, string) {
	stamp := ""
	if len(s) >= 8 && s[2] == ':' && s[5] == ':' {
		stamp = s[:8]
		s = strings.TrimLeft(s[8:], " ")
	}
	level := 1
	head, tail, _ := strings.Cut(s, " ")
	switch strings.ToUpper(strings.Trim(head, "[]:")) {
	case "INFO", "DEBUG":
		s = tail
	case "WARN", "WARNING":
		level = 2
		s = tail
	case "ERROR", "CRITICAL", "FATAL":
		level = 3
		s = tail
	case "SUCCESS", "DONE":
		level = 4
		s = tail
	default:
		u := strings.ToUpper(s)
		switch {
		case strings.Contains(u, "ERROR:") || strings.HasPrefix(u, "TRACEBACK") || strings.Contains(u, "FAILED"):
			level = 3
		case strings.Contains(u, "WARNING:"):
			level = 2
		case strings.HasPrefix(u, "操作完成") || strings.Contains(u, "已就绪") || strings.HasPrefix(u, "SUCCESSFULLY"):
			level = 4
		}
	}
	return stamp, level, strings.TrimLeft(s, " ")
}
func included(level int) bool { return filter == 0 || filter == level || filter == 1 && level == 4 }
func addLine(s string) {
	if len(s) < 8 || s[2] != ':' || s[5] != ':' {
		s = time.Now().Format("15:04:05") + "   " + s
	}
	lines = append(lines, s)
	if len(lines) > 2000 {
		if edit != 0 {
			_, level, _ := splitEntry(lines[0])
			counts[level]--
			if included(level) {
				removed++
			}
		}
		lines[0] = ""
		lines = lines[1:]
	}
	if edit != 0 {
		pending++
	}
}

// RTF escapes all user text, including braces and non-BMP characters.
func escapeLog(b *strings.Builder, s string) {
	chinese := false
	for _, c := range utf16.Encode([]rune(s)) {
		wide := c >= 0x2e80 && c <= 0x9fff || c >= 0xff00 && c <= 0xffef
		if wide != chinese {
			if wide {
				b.WriteString("\\f1 ")
			} else {
				b.WriteString("\\f0 ")
			}
			chinese = wide
		}
		switch c {
		case 92, 123, 125:
			b.WriteByte(92)
			b.WriteByte(byte(c))
		case 9:
			b.WriteString(`\tab `)
		case 10, 13:
			b.WriteByte(' ')
		default:
			if c >= 32 && c < 127 {
				b.WriteByte(byte(c))
			} else {
				b.WriteString(`\u`)
				b.WriteString(strconv.Itoa(int(int16(c))))
				b.WriteByte('?')
			}
		}
	}
	if chinese {
		b.WriteString("\\f0 ")
	}
}
func insertRows(rows []string) {
	var b strings.Builder
	b.WriteString(`{\rtf1\ansi\deff0{\fonttbl{\f0\fmodern Cascadia Mono;}{\f1 Microsoft YaHei UI;}}{\colortbl ;\red148\green150\blue163;\red121\green184\blue255;\red255\green190\blue95;\red255\green119\blue132;\red83\green218\blue168;\red225\green226\blue232;}\pard\tx1430\tx2660\sa55\f0\fs22 `)
	visible := false
	for _, line := range rows {
		stamp, level, body := splitEntry(line)
		counts[level]++
		if !included(level) {
			continue
		}
		visible = true
		b.WriteString(`\cf1 `)
		escapeLog(&b, stamp)
		fmt.Fprintf(&b, `\tab\cf%d\b %s\b0\tab\cf6 `, level+1, levels[level])
		escapeLog(&b, body)
		b.WriteString(`\par `)
	}
	if !visible {
		return
	}
	b.WriteByte('}')
	data := append([]byte(b.String()), 0)
	opt := [2]uint32{2, 0}
	send(edit, 177, 0x7fffffff, 0x7fffffff)
	send(edit, 0x461, ptr(&opt), ptr(&data[0]))
}
func scrollEnd() { send(edit, 177, 0x7fffffff, 0x7fffffff); send(edit, 183, 0, 0) }
func renderAll() {
	if edit == 0 {
		return
	}
	send(edit, 11, 0, 0)
	call("SetWindowTextW", edit, str(""))
	counts = [5]int{}
	pending = 0
	removed = 0
	noMatch = false
	insertRows(lines)
	if follow {
		scrollEnd()
	} else {
		send(edit, 177, 0, 0)
		send(edit, 183, 0, 0)
	}
	send(edit, 11, 1, 0)
	call("InvalidateRect", edit, 0, 1)
	repaint()
}
func flushLines() {
	if edit == 0 || pending == 0 {
		return
	}
	if pending >= len(lines) {
		renderAll()
		return
	}
	var sel [2]int32
	send(edit, 176, ptr(&sel[0]), ptr(&sel[1]))
	first := int(send(edit, 206, 0, 0))
	cut := 0
	if removed > 0 {
		cut = int(int32(send(edit, 187, uintptr(removed), 0)))
		if cut < 0 {
			renderAll()
			return
		}
		send(edit, 177, 0, uintptr(cut))
		send(edit, 194, 0, str(""))
	}
	insertRows(lines[len(lines)-pending:])
	if follow && sel[0] == sel[1] {
		scrollEnd()
	} else {
		send(edit, 177, uintptr(max(0, int(sel[0])-cut)), uintptr(max(0, int(sel[1])-cut)))
		send(edit, 182, 0, uintptr(max(0, first-removed))-send(edit, 206, 0, 0))
	}
	removed = 0
	pending = 0
	repaint()
}
func shortcut(m message) bool {
	if edit == 0 || m.id != 256 {
		return false
	}
	if m.wp == 'F' && call("GetKeyState", 17)&0x8000 != 0 {
		call("SetFocus", search)
		send(search, 177, 0, ^uintptr(0))
		return true
	}
	if m.wp == 114 || m.hwnd == search && m.wp == 13 {
		button(101)
		return true
	}
	if m.hwnd == search && m.wp == 27 {
		call("SetWindowTextW", search, str(""))
		call("SetFocus", edit)
		return true
	}
	if m.wp == 9 {
		return call("IsDialogMessageW", hwnd, ptr(&m)) != 0
	}
	return false
}
