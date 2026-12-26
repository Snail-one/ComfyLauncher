package comfy

import (
	"encoding/binary"
	"golang.org/x/sys/windows"
	"net"
	"path/filepath"
	"strconv"
	"unsafe"
)

func Available(port int) bool {
	l, err := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func NextPort(port int) int {
	p := port
	for i := 0; i < 100; i++ {
		p++
		if p > 65535 {
			p = 1024
		}
		if Available(p) {
			return p
		}
	}
	return 0
}

// GetExtendedTcpTable, TCP_TABLE_OWNER_PID_LISTENER for IPv4.
// Each MIB_TCPROW_OWNER_PID has six DWORDs. The port is in network order.
func Listener(port int) (string, uint32) {
	table := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")
	size := uint32(4096)
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, size)
		rc, _, _ := table.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, windows.AF_INET, 3, 0)
		if rc == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
			continue
		}
		if rc != 0 || size < 4 {
			break
		}
		rows := buf[4:size]
		for len(rows) >= 24 {
			row := rows[:24]
			rows = rows[24:]
			addr := binary.BigEndian.Uint32(row[4:])
			if (addr != 0 && addr != 0x7f000001) || int(binary.BigEndian.Uint16(row[8:])) != port {
				continue
			}
			pid := binary.LittleEndian.Uint32(row[20:])
			h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
			if err == nil {
				defer windows.CloseHandle(h)
				path := make([]uint16, 32768)
				n := uint32(len(path))
				if windows.QueryFullProcessImageName(h, 0, &path[0], &n) == nil {
					return filepath.Base(windows.UTF16ToString(path[:n])), pid
				}
			}
			return "未知程序", pid
		}
		break
	}
	return "", 0
}
