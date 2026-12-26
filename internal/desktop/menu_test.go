package desktop

import (
	"comfylauncher/internal/gpu"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
)

func TestMenuRender(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	oldStats, oldState, oldURL, oldBusy, oldOwned := stats, state, url, busy, owned
	defer func() { stats, state, url, busy, owned = oldStats, oldState, oldURL, oldBusy, oldOwned }()
	state = "运行中"
	busy = true
	owned = true
	url = "http://127.0.0.1:28158"
	if err := json.Unmarshal([]byte(`{"system":{"comfyui_version":"0.50.0","ram_total":103079215104,"ram_free":64424509440},"devices":[{"name":"cuda:0 NVIDIA GeForce RTX 5070 Ti : cudaMallocAsync","type":"cuda","vram_total":17179869184,"vram_free":6442450944}]}`), &stats); err != nil {
		t.Fatal(err)
	}
	if _, _, ratio := gpuInfo(); ratio != 0.625 {
		t.Fatal(ratio)
	}
	p := popup{scale: 144, sensors: gpu.Sample{FanRPM: []int{1250, 1280}, Temperature: 37, Load: 3, Watts: 51, HasTemp: true, HasLoad: true, HasPower: true}}
	p.initFonts()
	defer p.releaseFonts()
	rows := menuRows()
	w, h := int(p.size(288)), 0
	for _, r := range rows {
		h += int(p.size(r.height))
		if r.id == 31 && !r.disabled {
			t.Fatal("update during service")
		}
	}
	dc := ink("CreateCompatibleDC", 0)
	defer ink("DeleteDC", dc)
	var pixels *byte
	header := [10]int32{40, int32(w), -int32(h), 32<<16 | 1}
	bmp := ink("CreateDIBSection", dc, ptr(&header), 0, ptr(&pixels), 0, 0)
	if bmp == 0 {
		t.Fatal("bitmap")
	}
	defer ink("DeleteObject", bmp)
	old := ink("SelectObject", dc, bmp)
	defer ink("SelectObject", dc, old)
	var y int32
	for _, row := range rows {
		d := drawItem{dc: dc, r: rect{0, y, int32(w), y + p.size(row.height)}}
		if row.id == 5 {
			d.state = 1
		}
		p.paint(d, row)
		y = d.r.b
	}
	ink("GdiFlush")
	raw := unsafe.Slice(pixels, w*h*4)
	if raw[0] != 0x1b {
		t.Fatal("background")
	}
	if path := os.Getenv("COMFY_MENU_PREVIEW"); path != "" {
		out := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(raw); i += 4 {
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = raw[i+2], raw[i+1], raw[i], 255
		}
		f, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = png.Encode(f, out); e != nil {
			t.Fatal(e)
		}
	}
}

func TestConfigFolderBesideExe(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "带 空格", ".comfylauncher")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+".exe", nil, 0644); err != nil {
		t.Fatal(err)
	}
	cmd, err := folderCommand(dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(cmd.Path) != "explorer.exe" || len(cmd.Args) != 2 || cmd.Args[1] != dir {
		t.Fatal(cmd.Args)
	}
	if _, err = folderCommand(dir + ".exe"); err == nil {
		t.Fatal("executable accepted as directory")
	}
}
