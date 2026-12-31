package desktop

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"myherdr/internal/config"

	"github.com/egoist/mygo/ui"
)

func TestDisplayZoom(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(cfg)
	defer a.shutdown()
	first := zoomDisplay{id: "A", pointsPerInch: 110, dpi: 220}
	second := zoomDisplay{id: "B", pointsPerInch: 99.6, dpi: 220}
	third := zoomDisplay{id: "C", pointsPerInch: 100.4, dpi: 160}
	display := first
	a.zoom = windowZoom{history: make(config.ZoomHistory), locate: func() zoomDisplay { return display }, persist: true}
	var ctx *ui.Context
	v := ui.NewTester(func() {
		ctx = ui.Current()
		a.post = ctx.Post
		a.zoomShortcuts()
		a.updateZoom(0, false)
	}, 800, 600)
	defer v.Close()
	check := func(want int) {
		t.Helper()
		v.Frame()
		if got := int(ctx.Zoom()*100 + 0.5); got != want {
			t.Fatalf("on %q got %d, want %d", display.id, got, want)
		}
		if display.id != "" && a.zoom.history[display.id].ZoomPercent != want {
			t.Fatalf("wrong stored value for %q: %+v", display.id, a.zoom.history)
		}
	}
	move := func(d zoomDisplay, want int) {
		t.Helper()
		display = d
		a.post(func() { a.updateZoom(0, false) })
		check(want)
	}
	check(100)
	for range 3 {
		v.Key(ui.Cmd, ui.KeyEqual)
	}
	check(130)
	move(second, 130)
	for range 4 {
		v.Key(ui.Cmd, ui.KeyMinus)
	}
	check(90)
	move(first, 130)
	move(third, 90)
	v.Key(ui.Cmd, ui.Key0)
	check(100)
	move(first, 130)
	move(zoomDisplay{id: "D", pointsPerInch: 100}, 100)
	move(second, 90)
	move(first, 130)
	move(zoomDisplay{id: "E", pointsPerInch: 100}, 90)
	move(zoomDisplay{}, 90)
	if a.zoom.current != "E" || len(a.zoom.history) != 5 {
		t.Fatal("missing display changed history")
	}
	first.pointsPerInch = 100
	move(first, 130)
	if a.zoom.history["A"].PointsPerInch != 100 {
		t.Fatal("density not updated on exact ID match")
	}
	first.pointsPerInch = 112
	move(first, 130)
	path := filepath.Join(dir, "myherdr", "zoom.json")
	file, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	move(first, 130)
	if after, err := os.Stat(path); err != nil || !os.SameFile(file, after) {
		t.Fatal("same screen triggered a write", err)
	}
	saved, err := config.LoadZoom()
	if err != nil || !maps.Equal(saved, a.zoom.history) {
		t.Fatal(saved, err)
	}
	a.zoom.history, a.zoom.current = saved, ""
	v.SetZoom(1)
	move(first, 130)
	move(zoomDisplay{id: "F", pointsPerInch: 100}, 90)
	display = first
	v.Key(ui.Cmd, ui.KeyMinus)
	check(120)
	if a.zoom.history["F"].ZoomPercent != 90 {
		t.Fatal("shortcut changed the previous screen")
	}
	move(zoomDisplay{id: "unknown"}, 120)
	move(second, 90)
	move(zoomDisplay{id: "another"}, 90)
	if a.actionErr != "" {
		t.Fatal(a.actionErr)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	v.Key(ui.Cmd, ui.KeyEqual)
	check(100)
	if a.actionErr == "" {
		t.Fatal("missing save error")
	}
	move(second, 90)
	move(zoomDisplay{id: "another"}, 100)
}
