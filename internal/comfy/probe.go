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

func Probe(addr string) string {
	c, e := net.DialTimeout("tcp", strings.TrimPrefix(addr, "http://"), time.Second)
	if e != nil {
		if errors.Is(e, windows.WSAECONNREFUSED) {
			return "free"
		}
		return "busy"
	}
	c.Close()
	res, e := client.Get(addr + "/system_stats")
	if e != nil {
		return "busy"
	}
	defer res.Body.Close()
	var j struct {
		System struct {
			Version string `json:"comfyui_version"`
		}
	}
	if res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&j) == nil && j.System.Version != "" {
		return "ready"
	}
	return "busy"
}
