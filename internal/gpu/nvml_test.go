package gpu

import (
	"os"
	"testing"
)

func TestDriver(t *testing.T) {
	model := os.Getenv("COMFY_TEST_GPU")
	if model == "" {
		t.Skip("requires NVIDIA GPU")
	}
	d := Open(model)
	if d == 0 {
		t.Fatal("GPU unavailable")
	}
	defer d.Close()
	s := d.Read()
	t.Logf("%+v", s)
	if !s.HasTemp || !s.HasLoad || !s.HasPower || s.Load > 100 {
		t.Fatal("missing readings")
	}
}
