package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	if _, e := Load(dir); e == nil {
		t.Fatal("missing main.py")
	}
	if e := os.WriteFile(filepath.Join(dir, "main.py"), nil, 0644); e != nil {
		t.Fatal(e)
	}
	c, e := Load(dir)
	if e != nil || c.Port != 8188 || !c.Manager || Path(dir) != filepath.Join(dir, "ComfyLauncher", "launcher.json") {
		t.Fatal(c, e)
	}
	for _, bad := range []string{`{"Port":0}`, `{"Args":["--listen"]}`, `{"Args":["--port=88"]}`} {
		if e := os.WriteFile(Path(dir), []byte(bad), 0644); e != nil {
			t.Fatal(e)
		}
		if _, e := Load(dir); e == nil {
			t.Fatal(bad)
		}
	}
}
