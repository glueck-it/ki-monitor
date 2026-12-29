package main

import (
	"testing"
	"time"
)

func TestParseProc(t *testing.T) {
	r, ok := parseStat("42 (a) (b c) S 7 1 1 0 -1 0 0 0 0 0 150 50 0 0 20 0 3 0 1000 1 1")
	if !ok || r.Name != "a) (b c" || r.PPID != 7 || r.CPU != 2*time.Second || r.Start != bootMillis+10000 {
		t.Errorf("%+v", r)
	}
	if got := parseStatm("900 300 100 1 0 1 0"); got != 200 {
		t.Error(got)
	}
	for in, want := range map[string]string{
		"0100007F:1538":                         "127.0.0.1:5432",
		"0000000000000000FFFF00000100007F:1538": "127.0.0.1:5432",
		"00000000000000000000000001000000:01BB": "[::1]:443",
	} {
		if a, ok := parseHexAddr(in); !ok || a.String() != want {
			t.Errorf("%s: %v", in, a)
		}
	}
}
