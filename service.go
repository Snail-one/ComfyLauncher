package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type Config struct {
	Port                            int
	AutoStart, AutoBrowser, Manager bool
	Args                            []string
}

var cfg = Config{Port: 8188, AutoStart: true, AutoBrowser: true, Manager: true, Args: []string{}}
var home, url string
var events = make(chan func(), 128)
var state = "未启动"
var busy, owned, restarting, exiting, probing bool
var current windows.Handle
var revision int

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

func report(s string) {
	s = strings.TrimSpace(ansi.ReplaceAllString(s, ""))
	if s == "" {
		return
	}
	if len(s) > 4096 {
		s = s[:4096] + "…"
	}
	line := time.Now().Format("15:04:05") + "   " + s
	events <- func() { writeLine(line) }
}
func writeLine(line string) {

	addLine(line)
}
func status(s string)             { revision++; state = s; refresh() }
func fail(e error)                { status("操作失败"); writeLine("ERROR  " + e.Error()); show() }
func rootFile(s string) string    { return filepath.Join(home, s) }
func dataFile(name string) string { return filepath.Join(home, "ComfyLauncher", name) }
func configPath() string          { return dataFile("launcher.json") }

func setup() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home = filepath.Dir(exe)
	if st, e := os.Stat(rootFile("main.py")); e != nil || st.IsDir() {
		return errors.New("请把 ComfyLauncher.exe 放到 ComfyUI 根目录，与 main.py 放在一起。")
	}
	if err = os.MkdirAll(dataFile(""), 0755); err != nil {
		return err
	}
	b, err := os.ReadFile(configPath())
	if errors.Is(err, os.ErrNotExist) {
		b, _ = json.MarshalIndent(cfg, "", "  ")
		err = os.WriteFile(configPath(), b, 0644)
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, &cfg); err != nil {
		return err
	}
	if cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("请检查 launcher.json 的 Port")
	}
	for _, a := range cfg.Args {
		if a == "--port" || strings.HasPrefix(a, "--port=") || strings.HasPrefix(a, "--listen") || strings.HasPrefix(a, "--tls-") {
			return errors.New("请在 Port 字段设置端口。启动器仅支持本地 HTTP。")
		}
	}
	url = "http://127.0.0.1:" + strconv.Itoa(cfg.Port)
	return nil
}

var client = &http.Client{Timeout: 1800 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func probe(addr string) string {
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
func lockPort() (windows.Handle, error) {
	p := filepath.Join(os.TempDir(), fmt.Sprintf("ComfyUI-start-%d.lock", cfg.Port))
	return windows.CreateFile(windows.StringToUTF16Ptr(p), windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
}
func launch(mode string) {
	if busy {
		if owned && state == "运行中" {
			open(url)
		} else {
			show()
		}
		return
	}
	busy = true
	status("检查端口")
	go func() {
		result := probe(url)
		events <- func() {
			busy = false
			if result == "ready" {
				status("外部运行")
				if mode == "start" {
					open(url)
				} else if mode == "update" {
					fail(errors.New("请先关闭外部 ComfyUI 再更新"))
				}
				return
			}
			if result != "free" {
				fail(fmt.Errorf("端口 %d 被占用或服务未响应", cfg.Port))
				return
			}
			if mode == "detect" {
				status("未启动")
				return
			}
			lock, e := lockPort()
			if e != nil {
				fail(fmt.Errorf("启动锁不可用，可能正在启动或更新：%w", e))
				return
			}
			busy = true
			if mode == "start" {
				status("正在启动")
			} else {
				status("正在更新")
				show()
			}
			go run(mode, lock)
		}
	}()
}
func run(mode string, lock windows.Handle) {
	py := rootFile(".venv\\Scripts\\python.exe")
	_, err := os.Stat(py)
	if err == nil {
		_, err = exec.LookPath("uv")
	}
	if err == nil {
		_, err = os.Stat(rootFile("main.py"))
	}
	if err == nil && mode == "start" {
		args := []string{"run", "--no-sync", "python", "-u", "main.py", "--port", strconv.Itoa(cfg.Port)}
		if cfg.Manager {
			args = append(args, "--enable-manager")
		}
		err = command(true, "uv", append(args, cfg.Args...)...)
	} else if err == nil {
		gitArgs := []string{"pull", "--ff-only"}
		pip := []string{"pip", "install", "--python", py, "-r", "requirements.txt", "-r", "manager_requirements.txt"}
		if mode == "check" {
			gitArgs = []string{"status", "-sb"}
			pip = append(pip, "--dry-run")
		}
		if err = command(false, "git", gitArgs...); err == nil {
			err = command(false, "uv", pip...)
		}
	}
	windows.CloseHandle(lock)
	events <- func() {
		stopped := state == "正在停止"
		busy = false
		owned = false
		current = 0
		if exiting {
			quit()
			return
		}
		if err != nil && !stopped {
			fail(err)
			return
		}
		status("未启动")
		if mode != "start" {
			writeLine("操作完成  " + mode)
		} else {
			writeLine("服务已停止")
		}
		if restarting {
			restarting = false
			launch("start")
		}
	}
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
func command(service bool, name string, args ...string) error {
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
	cmd.Dir = home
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
	if service {
		events <- func() { current = job; owned = true; poll() }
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
	if service {
		ack := make(chan struct{})
		events <- func() { current = 0; owned = false; revision++; close(ack) }
		<-ack
	}
	windows.TerminateJobObject(job, 0)
	select {
	case <-done:
	case <-time.After(time.Second):
	}
	return e
}
func poll() {
	if probing || (!owned && busy) || state == "正在停止" || (!owned && state != "外部运行") {
		return
	}
	probing = true
	rev := revision
	go func() {
		s := probe(url)
		events <- func() {
			probing = false
			if rev != revision {
				return
			}
			if owned && s == "ready" && state != "运行中" {
				status("运行中")
				writeLine("ComfyUI 已就绪  " + url)
				if cfg.AutoBrowser {
					open(url)
				}
			}
			if !owned && s == "free" {
				status("未启动")
			}
		}
	}()
}
func stop(restart, exit bool) {
	if !owned || current == 0 {
		return
	}
	if !confirm("此操作将终止本启动器管理的 ComfyUI 进程树，正在生成的任务会中断。继续吗？") {
		return
	}
	if current == 0 {
		return
	}
	if e := windows.TerminateJobObject(current, 1); e != nil {
		fail(e)
		return
	}
	restarting = restart
	exiting = exit
	status("正在停止")
}
