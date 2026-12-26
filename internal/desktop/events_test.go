package desktop

import (
	"runtime"
	"testing"
)

func TestEventWake(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// HWND_MESSAGE: exercise the OS queue without showing a window.
	h := call("CreateWindowExW", 0, str("STATIC"), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if h == 0 {
		t.Fatal("create message window")
	}
	defer call("DestroyWindow", h)
	eventTarget.Store(h)
	defer eventTarget.Store(0)
	defer wakePending.Store(false)
	var msg message
	take := func() bool { return call("PeekMessageW", ptr(&msg), h, eventsMsg, eventsMsg, 1) != 0 }
	count := 0
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range cap(events) {
			enqueue(func() {
				if count != i {
					t.Errorf("event %d arrived at %d", i, count)
				}
				count++
			})
		}
	}()
	<-done
	if !take() || take() {
		t.Fatal("expected one coalesced notification")
	}
	dispatch(h, eventsMsg, 0, 0)
	if count != eventBatch || !take() {
		t.Fatal("missing next batch", count)
	}
	dispatch(h, eventsMsg, 0, 0)
	if count != cap(events) || take() || wakePending.Load() {
		t.Fatal("queue not idle", count)
	}
	enqueue(func() { count++ })
	if !take() {
		t.Fatal("lost wake after idle")
	}
	dispatch(h, eventsMsg, 0, 0)
	if count != cap(events)+1 {
		t.Fatal("missing final callback")
	}
}
