package desktop

import (
	"comfylauncher/internal/gpu"
	"fmt"
	"strings"
	"time"
)

func nvidiaModel() string {
	for _, d := range stats.Devices {
		if d.Type == "cpu" || d.Total <= 0 {
			continue
		}
		model := strings.Split(d.Name, " : ")[0]
		if i := strings.Index(model, "NVIDIA "); i >= 0 {
			return model[i:]
		}
		break
	}
	return ""
}

func (p *popup) monitorGPU(model string) {
	d := gpu.Open(model)
	if d == 0 {
		return
	}
	defer d.Close()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-p.stopGPU:
			return
		default:
		}
		s := d.Read()
		select {
		case <-p.stopGPU:
			return
		case events <- func() {
			if activeMenu == p {
				p.sensors = s
				refreshHeader()
			}
		}:
			wakeUI()
		}
		select {
		case <-p.stopGPU:
			return
		case <-ticker.C:
		}
	}
}

func sensorLabels(s gpu.Sample) (string, string, string, uintptr) {
	temp, load, power, c := "—", "—", "—", uintptr(muted)
	if s.HasTemp {
		temp = fmt.Sprintf("%d°C", s.Temperature)
		c = 0xa4dc58
		if s.Temperature >= 80 {
			c = 0x8585ff
		} else if s.Temperature >= 60 {
			c = 0x62cfff
		}
	}
	if s.HasLoad {
		load = fmt.Sprintf("%d%%", s.Load)
	}
	if s.HasPower {
		power = fmt.Sprintf("%d W", s.Watts)
	}
	return temp, load, power, c
}

func fanLabels(rpm []int) (string, string, uintptr) {
	values := make([]string, len(rpm))
	running, missing := 0, 0
	for i, n := range rpm {
		if n < 0 {
			missing++
			values[i] = "—"
			continue
		}
		if n > 0 {
			running++
		}
		values[i] = fmt.Sprint(n)
	}
	if missing == len(rpm) {
		return "未知", "—", muted
	}
	text := strings.Join(values, " / ") + " RPM"
	switch {
	case running > 0 && running+missing == len(rpm):
		return "运行中", text, 0xa4dc58
	case running > 0:
		return "部分运行", text, 0xa4dc58
	case missing > 0:
		return "未知", text, muted
	default:
		return "停转", "0 RPM", muted
	}
}
