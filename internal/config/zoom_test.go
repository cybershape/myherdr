package config

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func TestZoomHistory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
	got, err := LoadZoom()
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	path := filepath.Join(dir, "myherdr", "zoom.json")
	data := `{"a":{"zoomPercent":130,"dpi":218.5,"pointsPerInch":109.2,"lastUsed":12},
		"b":{"zoomPercent":70,"dpi":"unknown","pointsPerInch":-5,"lastUsed":-1},
		"c":{"zoomPercent":201},"d":{"zoomPercent":69},"e":false,"f":null}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	want := ZoomHistory{"a": {ZoomPercent: 130, DPI: 218.5, PointsPerInch: 109.2, LastUsed: 12}, "b": {ZoomPercent: 70}}
	got, err = LoadZoom()
	if err != nil || !maps.Equal(want, got) {
		t.Fatal(got, err)
	}
	if err := SaveZoom(got); err != nil {
		t.Fatal(err)
	}
	got, err = LoadZoom()
	if err != nil || !maps.Equal(want, got) {
		t.Fatal(got, err)
	}
	if err := os.WriteFile(path, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadZoom(); err == nil || got == nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
