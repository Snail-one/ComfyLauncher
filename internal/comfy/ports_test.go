package comfy

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestListener(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	if Available(port) {
		t.Fatal("listener reported free")
	}
	if p := NextPort(port - 1); p == 0 || p == port || !Available(p) {
		t.Fatalf("bad suggestion %d", p)
	}
	if os.Getenv("COMFY_PORT_OWNER_TEST") != "1" {
		return
	}
	name, pid := Listener(port)
	exe, _ := os.Executable()
	if int(pid) != os.Getpid() || name != filepath.Base(exe) {
		t.Fatalf("owner %q pid %d", name, pid)
	}
}
