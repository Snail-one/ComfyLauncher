package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Port                            int
	AutoStart, AutoBrowser, Manager bool
	Args                            []string
}

func Default() Config {
	return Config{Port: 8188, AutoStart: true, AutoBrowser: true, Manager: true, Args: []string{}}
}

func Path(dir string) string { return filepath.Join(dir, "ComfyLauncher", "launcher.json") }

func Load(dir string) (Config, error) {
	cfg := Default()
	err := cfg.load(dir)
	return cfg, err
}

func (cfg *Config) load(dir string) error {
	var err error
	if st, e := os.Stat(filepath.Join(dir, "main.py")); e != nil || st.IsDir() {
		return errors.New("请把 ComfyLauncher.exe 放到 ComfyUI 根目录，与 main.py 放在一起。")
	}
	if err = os.MkdirAll(filepath.Dir(Path(dir)), 0755); err != nil {
		return err
	}
	b, err := os.ReadFile(Path(dir))
	if errors.Is(err, os.ErrNotExist) {
		b, _ = json.MarshalIndent(*cfg, "", "  ")
		err = os.WriteFile(Path(dir), b, 0644)
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(b, cfg); err != nil {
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
	return nil
}
