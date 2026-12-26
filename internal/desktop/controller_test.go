package desktop

import (
	"comfylauncher/internal/process"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJob(t *testing.T) {
	old := home
	defer func() { home = old }()
	home = t.TempDir()
	t.Setenv("TMP", home)
	t.Setenv("TEMP", home)
	l, err := process.LockPort(8188)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = process.LockPort(8188); err == nil {
		t.Fatal("duplicate lock")
	}
	windows.CloseHandle(l)

	if err := os.WriteFile(filepath.Join(home, "worker.cmd"), []byte("@echo off\r\necho started\r\nping -n 20 127.0.0.1 >nul\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	probing = true
	defer func() { probing = false }()
	ch := make(chan error, 1)
	go func() {
		ch <- command(true, "cmd.exe", "/d", "/c", "worker.cmd")
	}()
	timeout := time.After(8 * time.Second)
	killed := false
	for {
		select {
		case fn := <-events:
			fn()
			if !killed && current != 0 && len(lines) > 0 && strings.HasSuffix(lines[len(lines)-1], "started") {
				time.Sleep(150 * time.Millisecond)
				if e := windows.TerminateJobObject(current, 1); e != nil {
					t.Fatal(e)
				}
				killed = true
			}
		case e := <-ch:
			if !killed || e == nil {
				t.Fatal("job", e)
			}
			return
		case <-timeout:
			t.Fatal("timeout")
		}
	}
}
