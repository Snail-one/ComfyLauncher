package comfy

import (
	"encoding/json"
	"errors"
	"golang.org/x/sys/windows"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 1800 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type Stats struct {
	System struct {
		RAMTotal int64  `json:"ram_total"`
		RAMFree  int64  `json:"ram_free"`
		Version  string `json:"comfyui_version"`
	}
	Devices []struct {
		Name  string
		Type  string
		Total int64 `json:"vram_total"`
		Free  int64 `json:"vram_free"`
	}
}

// PortState checks external service availability without requesting hardware data.
func PortState(addr string) string {
	c, e := net.DialTimeout("tcp", strings.TrimPrefix(addr, "http://"), time.Second)
	if e != nil {
		if errors.Is(e, windows.WSAECONNREFUSED) {
			return "free"
		}
		return "busy"
	}
	c.Close()
	return "listening"
}

func Probe(addr string) (string, Stats) {
	var j Stats
	if state := PortState(addr); state != "listening" {
		return state, j
	}
	return ReadStats(addr)
}

func ReadStats(addr string) (string, Stats) {
	var j Stats
	res, e := client.Get(addr + "/system_stats")
	if e != nil {
		return "busy", j
	}
	defer res.Body.Close()
	if res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&j) == nil && j.System.Version != "" {
		return "ready", j
	}
	return "busy", j
}
