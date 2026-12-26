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
	return Config{Port: 28158, AutoStart: true, AutoBrowser: true, Manager: true, Args: []string{}}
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

// SaveOptions updates only the three toggles, retaining other configuration fields.
func SaveOptions(dir string, c Config) error {
	return saveFields(dir, map[string]any{"Manager": c.Manager, "AutoBrowser": c.AutoBrowser, "AutoStart": c.AutoStart})
}

func SavePort(dir string, port int) error {
	if port < 1 || port > 65535 {
		return errors.New("端口无效")
	}
	return saveFields(dir, map[string]any{"Port": port})
}
func saveFields(dir string, changes map[string]any) error {
	path := Path(dir)
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(b, &fields); err != nil {
		return err
	}
	if fields == nil {
		return errors.New("launcher.json 需要 JSON 对象")
	}
	for key, val := range changes {
		for k := range fields {
			if strings.EqualFold(k, key) {
				delete(fields, k)
			}
		}
		fields[key], _ = json.Marshal(val)
	}
	b, err = json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "launcher-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
