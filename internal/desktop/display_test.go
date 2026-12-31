package desktop

import (
	"math"
	"testing"

	"github.com/egoist/mygo"
)

func TestWindowDisplay(t *testing.T) {
	displays := []zoomDisplay{
		{id: "a", bounds: mygo.Rectangle{X: -1000, Width: 1000, Height: 800}},
		{id: "b", bounds: mygo.Rectangle{Width: 1000, Height: 800}},
	}
	for _, tc := range []struct {
		x, width      int
		current, want string
	}{
		{-200, 400, "b", "b"}, {-200, 400, "a", "a"}, {-201, 400, "b", "a"}, {-199, 400, "a", "b"},
		{1000, 400, "a", ""}, {-50, 0, "b", ""}, {0, 1000, "a", "b"},
	} {
		r := mygo.Rectangle{X: tc.x, Width: tc.width, Height: 800}
		if got := windowDisplay(r, displays, tc.current); got.id != tc.want {
			t.Errorf("%+v: got %q", tc, got.id)
		}
	}
	if got := windowDisplay(displays[0].bounds, nil, "a"); got.id != "" {
		t.Fatal(got)
	}
}

func TestDisplayDensity(t *testing.T) {
	d := mygo.Display{ID: 1, Bounds: mygo.Rectangle{Width: 1600, Height: 1200}, ScaleFactor: 2}
	panel := panelInfo{uuid: "a", widthMM: 406.4, heightMM: 304.8, pixelWidth: 3200, pixelHeight: 2400}
	first := describeDisplay(d, panel)
	if math.Abs(first.pointsPerInch-100) > 0.001 || math.Abs(first.dpi-200) > 0.001 {
		t.Fatal(first)
	}
	d.ID, d.ScaleFactor = 2, 1
	d.Bounds.Width, d.Bounds.Height = d.Bounds.Height, d.Bounds.Width
	rotated := describeDisplay(d, panel)
	if rotated.id != first.id || rotated.pointsPerInch != first.pointsPerInch || rotated.dpi != first.dpi {
		t.Fatal(rotated)
	}
	panel.uuid = ""
	panel.pixelWidth, panel.pixelHeight = 0, 0
	unknown := describeDisplay(d, panel)
	if unknown.id == "" || unknown.id == first.id || unknown.pointsPerInch != first.pointsPerInch || unknown.dpi != 0 {
		t.Fatal(unknown)
	}
	d.ID = 3
	if describeDisplay(d, panel).id == unknown.id {
		t.Fatal("fallback ID ignored")
	}
	for _, bad := range []panelInfo{{}, {widthMM: math.NaN(), heightMM: 200}, {widthMM: 1200 * 25.4 / 72, heightMM: 1600 * 25.4 / 72, pixelWidth: 3200, pixelHeight: 2400}} {
		if got := describeDisplay(d, bad); got.pointsPerInch != 0 || got.dpi != 0 {
			t.Fatal(got)
		}
	}
}
