package comfy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbe(t *testing.T) {
	for body, want := range map[string]string{`{"system":{"comfyui_version":"0.50"}}`: "ready", "not ComfyUI": "busy"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		got, _ := Probe(s.URL)
		s.Close()
		after, _ := Probe(s.URL)
		if got != want || after != "free" {
			t.Fatal(got)
		}
	}
}
