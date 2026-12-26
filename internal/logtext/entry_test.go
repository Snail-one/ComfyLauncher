package logtext

import "testing"

func TestSplit(t *testing.T) {
	stamp, level, text := Split(Format("\x1b[31m[ERROR] 失败\x1b[0m"))
	if len(stamp) != 8 || level != 3 || text != "失败" {
		t.Fatal(stamp, level, text)
	}
}
