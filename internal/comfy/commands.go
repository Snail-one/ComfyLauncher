package comfy

import (
	"comfylauncher/internal/config"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

type Runner func(service bool, name string, args ...string) error

func Run(dir string, cfg config.Config, mode string, command Runner) error {
	py := filepath.Join(dir, ".venv\\Scripts\\python.exe")
	if _, err := os.Stat(py); err != nil {
		return err
	}
	if _, err := exec.LookPath("uv"); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "main.py")); err != nil {
		return err
	}
	return execute(cfg, mode, py, command)
}

func execute(cfg config.Config, mode, py string, command Runner) error {
	switch mode {
	case "start":
		args := []string{"run", "--no-sync", "python", "-u", "main.py", "--port", strconv.Itoa(cfg.Port)}
		if cfg.Manager {
			args = append(args, "--enable-manager")
		}
		return command(true, "uv", append(args, cfg.Args...)...)
	case "manager":
		return command(false, "uv", "pip", "install", "--python", py, "-r", "manager_requirements.txt")
	case "check", "update", "core":
		gitArgs := []string{"pull", "--ff-only"}
		pip := []string{"pip", "install", "--python", py, "-r", "requirements.txt", "-r", "manager_requirements.txt"}
		if mode == "core" {
			pip = pip[:len(pip)-2]
		}
		if mode == "check" {
			gitArgs = []string{"status", "-sb"}
			pip = append(pip, "--dry-run")
		}
		if err := command(false, "git", gitArgs...); err != nil {
			return err
		}
		return command(false, "uv", pip...)
	default:
		return fmt.Errorf("unknown operation %q", mode)
	}
}
