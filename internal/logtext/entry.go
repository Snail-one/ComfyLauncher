package logtext

import (
	"regexp"
	"strings"
	"time"
)

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

func Format(s string) string {
	s = strings.TrimSpace(ansi.ReplaceAllString(s, ""))
	if s == "" {
		return ""
	}
	if len(s) > 4096 {
		s = s[:4096] + "…"
	}
	line := time.Now().Format("15:04:05") + "   " + s
	return line
}

func Split(s string) (string, int, string) {
	stamp := ""
	if len(s) >= 8 && s[2] == ':' && s[5] == ':' {
		stamp = s[:8]
		s = strings.TrimLeft(s[8:], " ")
	}
	level := 1
	head, tail, _ := strings.Cut(s, " ")
	switch strings.ToUpper(strings.Trim(head, "[]:")) {
	case "INFO", "DEBUG":
		s = tail
	case "WARN", "WARNING":
		level = 2
		s = tail
	case "ERROR", "CRITICAL", "FATAL":
		level = 3
		s = tail
	case "SUCCESS", "DONE":
		level = 4
		s = tail
	default:
		u := strings.ToUpper(s)
		switch {
		case strings.Contains(u, "ERROR:") || strings.HasPrefix(u, "TRACEBACK") || strings.Contains(u, "FAILED"):
			level = 3
		case strings.Contains(u, "WARNING:"):
			level = 2
		case strings.HasPrefix(u, "操作完成") || strings.Contains(u, "已就绪") || strings.HasPrefix(u, "SUCCESSFULLY"):
			level = 4
		}
	}
	return stamp, level, strings.TrimLeft(s, " ")
}
