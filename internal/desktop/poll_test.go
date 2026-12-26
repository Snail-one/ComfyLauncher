package desktop

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestHardwarePollingOnlyWhileMenuOpen(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Write([]byte(`{"system":{"comfyui_version":"test"}}`))
	}))
	defer server.Close()
	prevState, prevURL, prevStats, prevMenu := state, url, stats, activeMenu
	prevOwned, prevBusy, prevProbe := owned, busy, probing
	defer func() {
		state, url, stats, activeMenu = prevState, prevURL, prevStats, prevMenu
		owned, busy, probing = prevOwned, prevBusy, prevProbe
	}()
	state, url, activeMenu = "运行中", server.URL, &popup{}
	owned, busy, probing = true, true, false
	wait := func() {
		select {
		case apply := <-events:
			apply()
		case <-time.After(3 * time.Second):
			t.Fatal("poll timeout")
		}
	}
	poll()
	wait()
	if stats.System.Version != "test" {
		t.Fatal("missing menu stats")
	}
	activeMenu = nil
	poll()
	if probing {
		t.Fatal("closed menu probed owned service")
	}
	state, owned, busy = "外部运行", false, false
	poll()
	wait()
	if requests.Load() != 1 {
		t.Fatalf("hardware requests = %d", requests.Load())
	}
}
