package desktop

import (
	"fmt"
	"math"
	"runtime"

	"github.com/egoist/mygo"
)

type panelInfo struct {
	uuid                    string
	widthMM, heightMM       float64
	pixelWidth, pixelHeight int
}

var readPanel = func(id int64) panelInfo { return panelInfo{} }

type zoomDisplay struct {
	id                 string
	bounds             mygo.Rectangle
	pointsPerInch, dpi float64
}

func describeDisplay(d mygo.Display, panel panelInfo) zoomDisplay {
	info := zoomDisplay{id: fmt.Sprintf("%s:id:%d", runtime.GOOS, d.ID), bounds: d.Bounds}
	if panel.uuid != "" {
		info.id = runtime.GOOS + ":uuid:" + panel.uuid
	}
	if panel.widthMM <= 0 || panel.heightMM <= 0 || d.Bounds.Width <= 0 || d.Bounds.Height <= 0 {
		return info
	}
	inches := math.Hypot(panel.widthMM, panel.heightMM) / 25.4
	points := math.Hypot(float64(d.Bounds.Width), float64(d.Bounds.Height)) / inches
	if !(points > 0) || math.IsInf(points, 0) || math.Abs(points-72) < 0.01 {
		return info
	}
	info.pointsPerInch = points
	if panel.pixelWidth > 0 && panel.pixelHeight > 0 {
		info.dpi = math.Hypot(float64(panel.pixelWidth), float64(panel.pixelHeight)) / inches
	}
	return info
}

func windowDisplay(r mygo.Rectangle, displays []zoomDisplay, current string) zoomDisplay {
	var best zoomDisplay
	area := 0
	for _, d := range displays {
		b := d.bounds
		w := min(b.X+b.Width, r.X+r.Width) - max(b.X, r.X)
		h := min(b.Y+b.Height, r.Y+r.Height) - max(b.Y, r.Y)
		if w > 0 && h > 0 && (w*h > area || w*h == area && d.id == current) {
			best, area = d, w*h
		}
	}
	return best
}
