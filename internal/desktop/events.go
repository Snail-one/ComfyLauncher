package desktop

import (
	"sync/atomic"
	"time"
)

const eventsMsg = 0x8052 // WM_APP + 82
const eventBatch = 80

var (
	eventTarget atomic.Uintptr
	wakePending atomic.Bool
	// Workers cannot use call(), whose procedure cache belongs to the UI thread.
	postEvent = user.NewProc("PostMessageW")
)

func enqueue(fn func()) {
	events <- fn
	wakeUI()
}

func wakeUI() {
	h := eventTarget.Load()
	if h == 0 || !wakePending.CompareAndSwap(false, true) {
		return
	}
	if ok, _, _ := postEvent.Call(h, eventsMsg, 0, 0); ok == 0 {
		// A full Windows message queue must not strand a pending job acknowledgement.
		wakePending.Store(false)
		time.AfterFunc(20*time.Millisecond, func() {
			if eventTarget.Load() == h && len(events) > 0 {
				wakeUI()
			}
		})
	}
}

func drainEvents() {
	// Allow producers to wake a nested message loop if a callback opens a dialog.
	wakePending.Store(false)
	for range min(len(events), eventBatch) {
		select {
		case fn := <-events:
			fn()
		default:
			flushLines()
			return
		}
	}
	flushLines()
	if len(events) > 0 {
		wakeUI()
	}
}
