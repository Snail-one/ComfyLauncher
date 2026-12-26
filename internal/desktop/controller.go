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

var stats comfy.Stats
var cfg config.Config
var home, url string
var events = make(chan func(), 128)
var state = "未启动"
var busy, owned, restarting, exiting, probing bool
var current windows.Handle
var revision int

func status(s string) { revision++; state = s; refresh() }

func fail(e error) { status("操作失败"); addLine("ERROR  " + e.Error()); flushLines(); show() }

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
		enqueue(func() { addLine(line) })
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
		result, info := comfy.Probe(url)
		var detail string
		var next int
		if mode == "start" && result != "ready" && (result != "free" || !comfy.Available(cfg.Port)) {
			result = "busy"
			name, pid := comfy.Listener(cfg.Port)
			detail = "无法识别占用程序，端口也可能被系统保留。"
			if pid != 0 {
				detail = fmt.Sprintf("占用程序    %s    (PID %d)", name, pid)
			}
			next = comfy.NextPort(cfg.Port)
		}
		enqueue(func() {
			busy = false
			if result == "ready" {
				stats = info
				refreshHeader()
				status("外部运行")
				if mode == "start" {
					open(url)
				} else if mode != "detect" {
					fail(errors.New("请先关闭外部 ComfyUI 再更新"))
				}
				return
			}
			if detail != "" {
				portConflict(detail, next)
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
			go run(mode, lock, cfg)
		})
	}()
}

func run(mode string, lock windows.Handle, cfg config.Config) {
	err := comfy.Run(home, cfg, mode, command)
	windows.CloseHandle(lock)
	enqueue(func() {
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
	})
}

func command(service bool, name string, args ...string) error {
	var onJob func(windows.Handle)
	if service {
		onJob = func(job windows.Handle) {
			if job != 0 {
				enqueue(func() { current = job; owned = true; poll() })
				return
			}
			// Retire the UI's handle before the worker closes the job.
			ack := make(chan struct{})
			enqueue(func() { current = 0; owned = false; revision++; close(ack) })
			<-ack
		}
	}
	return process.Run(home, report, onJob, name, args...)
}

// The job exit event already tracks the service we started.
func pollInterval() uintptr {
	if state == "正在启动" || (ready() && activeMenu != nil) {
		return 1000
	}
	if state == "外部运行" {
		return 10000
	}
	return 0
}

func poll() {
	if pollInterval() == 0 || probing || (!owned && busy) || state == "正在停止" || (!owned && state != "外部运行") {
		return
	}
	probing = true
	rev := revision
	addr := url
	menuAtStart := activeMenu
	externalOnly := state == "外部运行" && menuAtStart == nil
	check := comfy.Probe
	if externalOnly {
		check = func(addr string) (string, comfy.Stats) { return comfy.PortState(addr), comfy.Stats{} }
	} else if state == "运行中" {
		check = comfy.ReadStats
	}
	go func() {
		s, info := check(addr)
		enqueue(func() {
			probing = false
			if rev != revision || (ready() && menuAtStart != activeMenu) {
				if ready() && activeMenu != nil {
					poll()
				}
				return
			}
			if s == "ready" {
				stats = info
				refreshHeader()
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
		})
	}()
}

func stop(restart, exit bool) {
	if !owned || current == 0 {
		return
	}
	job := current
	title, action := "停止 ComfyUI", "停止服务"
	if restart {
		title, action = "重启 ComfyUI", "重启服务"
	} else if exit {
		title, action = "停止服务并退出启动器", "停止并退出"
	}
	if !confirm(title, "正在生成的任务会中断，未完成的结果可能丢失。请确认当前任务已完成。", action, true) {
		return
	}
	if current != job || !owned {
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

func portConflict(detail string, next int) {
	status("端口不可用")
	d := prompt{title: "端口不可用", message: fmt.Sprintf("端口 %d 被占用或服务未响应。\r\n%s", cfg.Port, detail), action: "重试"}
	if next != 0 {
		d.offerRetry = true
		d.action = "使用新端口"
		d.message += fmt.Sprintf("\r\n使用新端口将保存 %d 并启动 ComfyUI。", next)
	} else {
		d.message += "\r\n未找到可用端口，请释放原端口后重试。"
	}
	busy = true
	accepted := d.run()
	busy = false
	if accepted && next != 0 {
		if !comfy.Available(next) {
			addLine("建议端口已被占用，重新检查")
			launch("start")
			return
		}
		if err := config.SavePort(home, next); err != nil {
			fail(err)
			return
		}
		cfg.Port = next
		url = fmt.Sprintf("http://127.0.0.1:%d", next)
		addLine(fmt.Sprintf("已切换到端口 %d", next))
	}
	if accepted || d.retried {
		launch("start")
	} else {
		status("未启动")
	}
}
