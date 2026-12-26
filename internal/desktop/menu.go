package desktop

import (
	"comfylauncher/internal/config"
	"comfylauncher/internal/gpu"
	"fmt"
	"strings"
)

type menuRow struct {
	id                uintptr
	text, glyph       string
	children          []menuRow
	disabled, checked bool
	height            int
	model             string
	ramY              int
}

func action(id uintptr, text, glyph string) menuRow {
	return menuRow{id: id, text: text, glyph: glyph, height: 36}
}

func gap(n int) menuRow { return menuRow{disabled: true, height: n} }

func ready() bool { return state == "运行中" || state == "外部运行" }

func gpuInfo() (string, string, float64) {
	if ready() {
		for _, d := range stats.Devices {
			if d.Type == "cpu" || d.Total <= 0 {
				continue
			}
			name := strings.Split(d.Name, " : ")[0]
			if _, s, ok := strings.Cut(name, " NVIDIA "); ok {
				name = s
			}
			used := min(d.Total, max(0, d.Total-d.Free))
			return name, fmt.Sprintf("%.1f / %.1f GiB", float64(used)/(1<<30), float64(d.Total)/(1<<30)), float64(used) / float64(d.Total)
		}
	}
	return "", "", 0
}

func menuRows() []menuRow {
	head := gap(69)
	head.id = 99
	if name, _, _ := gpuInfo(); name != "" {
		head.height = 118
		head.model = nvidiaModel()
		if head.model != "" {
			head.height += 56
		}
	}
	if ready() && stats.System.RAMTotal > 0 {
		head.ramY = head.height - 8
		if head.height == 69 {
			head.ramY = 66
		}
		head.height = head.ramY + 48
	}
	rows := []menuRow{head, gap(13)}
	if ready() {
		rows = append(rows, action(1, "打开 ComfyUI", "\ue8a7"))
	} else if !busy {
		rows = append(rows, action(2, "启动服务", "\ue768"))
	}
	rows = append(rows, action(5, "实时日志", "\ue756"))
	active := owned && state != "正在停止"
	if active {
		rows = append(rows, gap(13), action(4, "重启服务…", "\ue72c"), action(3, "停止服务…", "\ue71a"))
	}
	dirs := action(30, "打开目录", "\ue8b7")
	dirs.children = []menuRow{action(8, "程序目录", "\ue8b7"), action(9, "模型目录", "\ue8b8"), action(10, "输出目录", "\ue91b"), action(13, "输入目录", "\ue8b5"), action(14, "工作流目录", "\ue8a5"), action(15, "插件目录", "\ue774"), action(16, "启动器配置目录", "\ue713")}
	updates := action(31, "更新管理", "\ue895")
	updates.disabled = busy || state == "外部运行"
	updates.children = []menuRow{action(6, "检查本地依赖", "\ue721"), gap(13), action(17, "更新 ComfyUI…", "\ue895"), action(18, "同步 Manager 依赖…", "\ue895"), action(7, "全部更新…", "\ue777")}
	prefs := action(32, "启动设置", "\ue713")
	prefs.children = []menuRow{action(21, "自动打开浏览器", ""), action(22, "启用 Manager", ""), action(23, "自动启动服务", ""), gap(13), action(11, "编辑配置文件…", "\ue70f")}
	for i, v := range []bool{cfg.AutoBrowser, cfg.Manager, cfg.AutoStart} {
		prefs.children[i].checked = v
	}
	exit := action(12, "退出启动器", "\ue7e8")
	if owned {
		exit.text = "停止服务并退出…"
	}
	exit.disabled = busy && !active
	return append(rows, gap(13), dirs, updates, prefs, gap(13), exit, gap(8))
}

func toggleSetting(id uintptr) {
	next := cfg
	switch id {
	case 21:
		next.AutoBrowser = !next.AutoBrowser
	case 22:
		next.Manager = !next.Manager
	case 23:
		next.AutoStart = !next.AutoStart
	}
	if err := config.SaveOptions(home, next); err != nil {
		showError(err.Error())
		return
	}
	cfg = next
}

type popup struct {
	sensors                      gpu.Sample
	stopGPU                      chan struct{}
	scale                        int
	normal, small, symbol, title uintptr
	rows                         []menuRow
	handle                       uintptr
	hot                          int
	bounds                       rect
	child                        *popup
	keyboardChild, childLeft     bool
}

var activeMenu *popup

func (p *popup) size(v int) int32 { return int32((v*p.scale + 48) / 96) }

func (p *popup) initFonts() {
	makeFont := func(n, weight int, name string) uintptr {
		return ink("CreateFontW", uintptr(-p.size(n)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, str(name))
	}
	p.normal = makeFont(14, 400, "Microsoft YaHei UI")
	p.small = makeFont(12, 400, "Microsoft YaHei UI")
	p.title = makeFont(17, 600, "Segoe UI")
	p.symbol = makeFont(15, 400, "Segoe MDL2 Assets")
}

func (p *popup) releaseFonts() {
	for _, f := range []uintptr{p.normal, p.small, p.title, p.symbol} {
		ink("DeleteObject", f)
	}
}

type drawItem struct {
	state uint32
	dc    uintptr
	r     rect
}

func usageBar(dc uintptr, bar rect, ratio float64, color uintptr) {
	diameter := uintptr(bar.b - bar.t)
	roundedWithDiameter(dc, bar, field, diameter)
	width := int32(float64(bar.r-bar.l)*min(1, max(0, ratio)) + 0.5)
	if width > 0 {
		bar.r = bar.l + width
		roundedWithDiameter(dc, bar, color, diameter)
	}
}

func (p *popup) paint(d drawItem, row menuRow) {
	dc, r := d.dc, d.r
	fill(dc, r, surface)
	u := p.size
	area := func(x, y, right, bottom int) rect {
		return rect{r.l + u(x), r.t + u(y), r.r - u(right), r.b - u(bottom)}
	}
	if row.id == 99 {
		color := uintptr(0xb0a39d)
		switch state {
		case "运行中", "外部运行":
			color = 0xa4dc58
		case "操作失败":
			color = 0x8585ff
		case "未启动":
		default:
			color = 0x62cfff
		}
		call("DrawIconEx", dc, uintptr(r.l+u(17)), uintptr(r.t+u(18)), icon(uintptr(u(32))), uintptr(u(32)), uintptr(u(32)), 0, 0, 3)
		line := func(x, y, right, h int) rect { q := area(x, y, right, 0); q.b = q.t + u(h); return q }
		label(dc, line(60, 11, 81, 24), p.title, light, "ComfyUI", 0)
		label(dc, line(15, 13, 17, 22), p.small, color, "●  "+state, 2)
		detail := strings.TrimPrefix(url, "http://")
		if ready() && stats.System.Version != "" {
			detail = "v" + stats.System.Version + "   ·   " + detail
		}
		label(dc, line(60, 36, 12, 20), p.small, muted, detail, 0)
		if name, usage, ratio := gpuInfo(); name != "" && row.height >= 118 {
			label(dc, line(17, 66, 126, 22), p.small, light, name, 0)
			label(dc, line(12, 66, 17, 22), p.small, muted, usage, 2)
			usageBar(dc, line(17, 95, 17, 5), ratio, accent)
		}
		if row.model != "" {
			temp, load, power, c := sensorLabels(p.sensors)
			label(dc, line(17, 108, 0, 22), p.small, c, "温度 "+temp, 0)
			label(dc, line(0, 108, 0, 22), p.small, light, "负载 "+load, 1)
			label(dc, line(0, 108, 17, 22), p.small, light, "功耗 "+power, 2)
			status, rpm, color := fanLabels(p.sensors.FanRPM)
			label(dc, line(17, 136, 0, 22), p.small, color, "风扇  "+status, 0)
			label(dc, line(100, 136, 17, 22), p.small, muted, rpm, 2)
		}
		if total := stats.System.RAMTotal; ready() && total > 0 && row.ramY > 0 {
			used := min(total, max(0, total-stats.System.RAMFree))
			y := row.ramY
			usageBar(dc, line(17, y+29, 17, 5), float64(used)/float64(total), 0xf49fbd)
			label(dc, line(17, y, 126, 22), p.small, light, "系统内存", 0)
			label(dc, line(12, y, 17, 22), p.small, muted, fmt.Sprintf("%.1f / %.1f GiB", float64(used)/(1<<30), float64(total)/(1<<30)), 2)
		}
		return
	}
	if row.id == 0 {
		if row.height == 13 {
			q := area(15, 6, 15, 0)
			q.b = q.t + max(1, u(1))
			fill(dc, q, 0x373131)
		}
		return
	}
	hot := d.state&1 != 0 && !row.disabled
	fg, ic := uintptr(light), uintptr(muted)
	if hot {
		rounded(dc, area(6, 1, 6, 1), field)
		ic = accent
	}
	if row.id == 3 || row.id == 12 {
		ic = 0x8484ff
		if hot {
			fg = ic
		}
	}
	if row.disabled {
		fg = 0x817979
		ic = fg
	}
	glyph := row.glyph
	if row.checked {
		glyph = "\ue73e"
		ic = accent
	}
	glyphRect := area(14, 0, 0, 0)
	glyphRect.r = glyphRect.l + u(24)
	label(dc, glyphRect, p.symbol, ic, glyph, 1)
	label(dc, area(47, 0, 32, 0), p.normal, fg, row.text, 0)
	if len(row.children) > 0 {
		arrow := "\ue76c"
		if p.childLeft {
			arrow = "\ue76b"
		}
		label(dc, area(0, 0, 16, 0), p.symbol, ic, arrow, 2)
	}
}
