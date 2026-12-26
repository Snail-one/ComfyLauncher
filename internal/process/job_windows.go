package process

import (
	"bufio"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func LockPort(port int) (windows.Handle, error) {
	p := filepath.Join(os.TempDir(), fmt.Sprintf("ComfyUI-start-%d.lock", port))
	return windows.CreateFile(windows.StringToUTF16Ptr(p), windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
}

// Keep the child suspended until the whole process tree belongs to our job.
func attach(job windows.Handle, pid uint32) error {
	p, e := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if e != nil {
		return e
	}
	defer windows.CloseHandle(p)
	if e = windows.AssignProcessToJobObject(job, p); e != nil {
		return e
	}
	snap, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if e != nil {
		return e
	}
	defer windows.CloseHandle(snap)
	var t windows.ThreadEntry32
	t.Size = uint32(unsafe.Sizeof(t))
	for e = windows.Thread32First(snap, &t); e == nil; e = windows.Thread32Next(snap, &t) {
		if t.OwnerProcessID == pid {
			h, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, t.ThreadID)
			if err != nil {
				return err
			}
			defer windows.CloseHandle(h)
			_, err = windows.ResumeThread(h)
			return err
		}
	}
	return e
}

func Run(dir string, report func(string), onJob func(windows.Handle), name string, args ...string) error {
	report("> " + name + " " + strings.Join(args, " "))
	job, e := windows.CreateJobObject(nil, nil)
	if e != nil {
		return e
	}
	defer windows.CloseHandle(job)
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, e = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); e != nil {
		return e
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1", "GIT_TERMINAL_PROMPT=0", "UV_NO_PROGRESS=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_SUSPENDED}
	r, w, e := os.Pipe()
	if e != nil {
		return e
	}
	defer r.Close()
	cmd.Stdout = w
	cmd.Stderr = w
	e = cmd.Start()
	w.Close()
	if e != nil {
		return e
	}
	if e = attach(job, uint32(cmd.Process.Pid)); e != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return e
	}
	if onJob != nil {
		onJob(job)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		br := bufio.NewReaderSize(r, 64*1024)
		for {
			line, _, err := br.ReadLine()
			if len(line) > 0 {
				report(string(line))
			}
			if err != nil {
				return
			}
		}
	}()
	e = cmd.Wait()
	if onJob != nil {
		onJob(0)
	}
	windows.TerminateJobObject(job, 0)
	select {
	case <-done:
	case <-time.After(time.Second):
	}
	return e
}
