package desktop

import (
	"comfylauncher/internal/gpu"
	"os"
	"testing"
	"time"
)

func TestSensorLabels(t *testing.T) {
	for temp, want := range map[int]uintptr{59: 0xa4dc58, 60: 0x62cfff, 79: 0x62cfff, 80: 0x8585ff} {
		_, load, power, color := sensorLabels(gpu.Sample{Temperature: temp, HasTemp: true, HasLoad: true})
		if color != want || load != "0%" || power != "—" {
			t.Fatal(temp, load, power, color)
		}
	}
}

func TestMonitorStops(t *testing.T) {
	model := os.Getenv("COMFY_TEST_GPU")
	if model == "" {
		t.Skip("requires NVIDIA GPU")
	}
	p := &popup{stopGPU: make(chan struct{})}
	old := activeMenu
	activeMenu = p
	defer func() { activeMenu = old }()
	done := make(chan struct{})
	go func() { defer close(done); p.monitorGPU(model) }()
	for i := 0; i < 2; i++ {
		select {
		case apply := <-events:
			apply()
		case <-time.After(3 * time.Second):
			close(p.stopGPU)
			t.Fatal("missing GPU sample")
		}
	}
	close(p.stopGPU)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("monitor did not stop")
	}
	if !p.sensors.HasTemp {
		t.Fatal("temperature missing")
	}
}
func TestFanLabels(t *testing.T) {
	for _, tc := range []struct {
		rpm          []int
		status, text string
	}{
		{nil, "未知", "—"}, {[]int{-1, -1}, "未知", "—"}, {[]int{0, -1}, "未知", "0 / — RPM"},
		{[]int{0, 0}, "停转", "0 RPM"}, {[]int{0, 900}, "部分运行", "0 / 900 RPM"},
		{[]int{1250, 1280}, "运行中", "1250 / 1280 RPM"},
	} {
		status, text, _ := fanLabels(tc.rpm)
		if status != tc.status || text != tc.text {
			t.Errorf("%v: %s %s", tc.rpm, status, text)
		}
	}
}
