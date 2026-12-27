package main

import (
	"testing"
	"time"
)

func TestWindowsTimezoneFallback(t *testing.T) {
	t.Setenv("GOROOT", t.TempDir())
	t.Setenv("ZONEINFO", t.TempDir())
	for _, name := range []string{"Asia/Shanghai", "America/New_York"} {
		if _, err := time.LoadLocation(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := time.LoadLocation("Example/NotAZone"); err == nil {
		t.Error("unknown timezone accepted")
	}
}
