package gpu

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

type Sample struct {
	FanRPM                     []int // -1 marks an unreadable channel.
	Temperature, Load, Watts   int
	HasTemp, HasLoad, HasPower bool
}

var (
	nvml        = windows.NewLazySystemDLL("nvml.dll")
	initDriver  = nvml.NewProc("nvmlInit_v2")
	shutdown    = nvml.NewProc("nvmlShutdown")
	count       = nvml.NewProc("nvmlDeviceGetCount_v2")
	device      = nvml.NewProc("nvmlDeviceGetHandleByIndex_v2")
	name        = nvml.NewProc("nvmlDeviceGetName")
	temperature = nvml.NewProc("nvmlDeviceGetTemperature")
	utilization = nvml.NewProc("nvmlDeviceGetUtilizationRates")
	fanCount    = nvml.NewProc("nvmlDeviceGetNumFans")
	fanSpeed    = nvml.NewProc("nvmlDeviceGetFanSpeedRPM")
	power       = nvml.NewProc("nvmlDeviceGetPowerUsage")
)

type Device uintptr

// Open matches the ComfyUI device by name. CUDA and NVML indices can differ.
func Open(model string) Device {
	for _, proc := range []*windows.LazyProc{initDriver, shutdown, count, device, name} {
		if proc.Find() != nil {
			return 0
		}
	}
	if rc, _, _ := initDriver.Call(); rc != 0 {
		return 0
	}
	var n uint32
	var selected Device
	if rc, _, _ := count.Call(uintptr(unsafe.Pointer(&n))); rc == 0 {
		for i := uint32(0); i < n; i++ {
			var h Device
			var buf [128]byte
			if rc, _, _ := device.Call(uintptr(i), uintptr(unsafe.Pointer(&h))); rc != 0 {
				continue
			}
			if rc, _, _ := name.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); rc != 0 {
				continue
			}
			if strings.EqualFold(model, windows.ByteSliceToString(buf[:])) {
				if selected != 0 {
					selected = 0
					break
				}
				selected = h
			}
		}
	}
	if selected == 0 {
		shutdown.Call()
	}
	return selected
}

func (d Device) Close() {
	if d != 0 {
		shutdown.Call()
	}
}

func (d Device) Read() Sample {
	var s Sample
	if d == 0 {
		return s
	}
	s.FanRPM = d.readFans()
	var t, mw uint32
	var load [2]uint32
	if temperature.Find() == nil {
		if rc, _, _ := temperature.Call(uintptr(d), 0, uintptr(unsafe.Pointer(&t))); rc == 0 {
			s.Temperature = int(t)
			s.HasTemp = true
		}
	}
	if utilization.Find() == nil {
		if rc, _, _ := utilization.Call(uintptr(d), uintptr(unsafe.Pointer(&load[0]))); rc == 0 {
			s.Load = int(load[0])
			s.HasLoad = true
		}
	}
	if power.Find() == nil {
		if rc, _, _ := power.Call(uintptr(d), uintptr(unsafe.Pointer(&mw))); rc == 0 {
			s.Watts = int((mw + 500) / 1000)
			s.HasPower = true
		}
	}
	return s
}

func (d Device) readFans() []int {
	if fanCount.Find() != nil || fanSpeed.Find() != nil {
		return nil
	}
	var n uint32
	if rc, _, _ := fanCount.Call(uintptr(d), uintptr(unsafe.Pointer(&n))); rc != 0 || n == 0 || n > 32 {
		return nil
	}
	rpm := make([]int, n)
	for i := range rpm {
		// nvmlFanSpeedInfo_v1_t encodes size and version in its first DWORD.
		var info struct{ Version, Fan, Speed uint32 }
		info.Version = uint32(unsafe.Sizeof(info)) | (1 << 24)
		info.Fan = uint32(i)
		rpm[i] = -1
		if rc, _, _ := fanSpeed.Call(uintptr(d), uintptr(unsafe.Pointer(&info))); rc == 0 && info.Speed != ^uint32(0) {
			rpm[i] = int(info.Speed)
		}
	}
	return rpm
}
