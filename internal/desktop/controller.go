package desktop

import (
	"comfylauncher/internal/comfy"
	"comfylauncher/internal/config"
	"comfylauncher/internal/logtext"
	"comfylauncher/internal/process"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

var cfg config.Config
var home, url string
var events = make(chan func(), 128)
var state = "未启动"
var busy, owned, restarting, exiting, probing bool
var current windows.Handle
var revision int

func status(s string) { revision++; state = s; refresh() }

func fail(e error) { status("操作失败"); addLine("ERROR  " + e.Error()); show() }

func rootFile(s string) string { return filepath.Join(home, s) }

func configPath() string { return config.Path(home) }

func setup() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home = filepath.Dir(exe)
	cfg, err = config.Load(home)
	url = fmt.Sprintf("http://127.0.0.1:%d", cfg.Port)
	return err
}

func report(s string) {
	line := logtext.Format(s)
	if line != "" {
		events <- func() { addLine(line) }
	}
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
		result := comfy.Probe(url)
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
			lock, e := process.LockPort(cfg.Port)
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
	err := comfy.Run(home, cfg, mode, command)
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
			addLine("操作完成  " + mode)
		} else {
			addLine("服务已停止")
		}
		if restarting {
			restarting = false
			launch("start")
		}
	}
}

func command(service bool, name string, args ...string) error {
	var onJob func(windows.Handle)
	if service {
		onJob = func(job windows.Handle) {
			if job != 0 {
				events <- func() { current = job; owned = true; poll() }
				return
			}
			// Retire the UI's handle before the worker closes the job.
			ack := make(chan struct{})
			events <- func() { current = 0; owned = false; revision++; close(ack) }
			<-ack
		}
	}
	return process.Run(home, report, onJob, name, args...)
}

func poll() {
	if probing || (!owned && busy) || state == "正在停止" || (!owned && state != "外部运行") {
		return
	}
	probing = true
	rev := revision
	go func() {
		s := comfy.Probe(url)
		events <- func() {
			probing = false
			if rev != revision {
				return
			}
			if owned && s == "ready" && state != "运行中" {
				status("运行中")
				addLine("ComfyUI 已就绪  " + url)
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
