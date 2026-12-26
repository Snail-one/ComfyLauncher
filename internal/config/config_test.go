package config

import (
	"encoding/json"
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
	if e != nil || c.Port != 28158 || !c.Manager || Path(dir) != filepath.Join(dir, "ComfyLauncher", "launcher.json") {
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

func TestSaveOptions(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(Path(dir)), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(dir), []byte(`{"Port":9191,"Args":["--cpu"],"Manager":true,"Future":13}`), 0644); err != nil {
		t.Fatal(err)
	}
	c := Default()
	c.Manager = false
	if err := SaveOptions(dir, c); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	var after struct {
		Config
		Future int
	}
	if err = json.Unmarshal(b, &after); err != nil || after.Future != 13 || after.Manager || after.Port != 9191 || after.Args[0] != "--cpu" {
		t.Fatal(string(b))
	}
}
func TestSavePort(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(Path(dir)), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(dir), []byte(`{"port":28158,"Manager":false,"Extra":"keep"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := SavePort(dir, 28159); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(Path(dir))
	var m map[string]any
	if err != nil || json.Unmarshal(b, &m) != nil || len(m) != 3 || m["Port"] != float64(28159) || m["Manager"] != false || m["Extra"] != "keep" {
		t.Fatalf("%s %v", b, err)
	}
}
