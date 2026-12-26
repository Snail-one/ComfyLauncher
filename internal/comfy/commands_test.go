package comfy

import (
	"comfylauncher/internal/config"
	"slices"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	for mode, want := range map[string][]string{
		"start":   {"uv run --no-sync python -u main.py --port 28158 --enable-manager"},
		"check":   {"git status -sb", "uv pip install --python python.exe -r requirements.txt -r manager_requirements.txt --dry-run"},
		"core":    {"git pull --ff-only", "uv pip install --python python.exe -r requirements.txt"},
		"manager": {"uv pip install --python python.exe -r manager_requirements.txt"},
		"update":  {"git pull --ff-only", "uv pip install --python python.exe -r requirements.txt -r manager_requirements.txt"},
	} {
		var got []string
		err := execute(config.Default(), mode, "python.exe", func(service bool, name string, args ...string) error {
			if service != (mode == "start") {
				t.Fatal(mode)
			}
			got = append(got, name+" "+strings.Join(args, " "))
			return nil
		})
		if err != nil || !slices.Equal(got, want) {
			t.Fatal(mode, got, err)
		}
	}
}
