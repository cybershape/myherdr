package desktop

import (
	"math"
	"time"

	"myherdr/internal/config"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type windowZoom struct {
	history config.ZoomHistory
	current string
	locate  func() zoomDisplay
	persist bool
}

func (a *app) trackZoom(w *mygo.Window) {
	history, err := config.LoadZoom()
	if err != nil {
		a.actionErr = err.Error()
		a.changed()
	}
	var displays []zoomDisplay
	a.zoom = windowZoom{history: history, persist: err == nil, locate: func() zoomDisplay {
		if displays == nil {
			for _, d := range mygo.Screen.Displays() {
				displays = append(displays, describeDisplay(d, readPanel(d.ID)))
			}
		}
		return windowDisplay(w.Bounds(), displays, a.zoom.current)
	}}
	pending := false
	schedule := func() {
		if pending || a.ctx.Err() != nil {
			return
		}
		pending = true
		a.post(func() {
			pending = false
			if a.ctx.Err() == nil {
				a.updateZoom(0, false)
			}
		})
	}
	w.OnMove(schedule)
	w.OnResize(schedule)
	w.OnEnterFullScreen(schedule)
	w.OnLeaveFullScreen(schedule)
	off := mygo.Screen.OnDisplaysChanged(func() {
		displays = nil
		schedule()
	})
	w.OnClosed(off)
	a.updateZoom(0, false)
}

func (z *windowZoom) preferred(d zoomDisplay, fallback int) int {
	if entry, ok := z.history[d.id]; ok {
		return entry.ZoomPercent
	}
	density := math.Round(d.pointsPerInch)
	if density <= 0 {
		return fallback
	}
	var recent config.DisplayZoom
	for _, entry := range z.history {
		if math.Round(entry.PointsPerInch) == density && (recent.ZoomPercent == 0 || entry.LastUsed > recent.LastUsed) {
			recent = entry
		}
	}
	if recent.ZoomPercent != 0 {
		return recent.ZoomPercent
	}
	return fallback
}

func (z *windowZoom) remember(d zoomDisplay, percent int) error {
	entry := z.history[d.id]
	entry.ZoomPercent = percent
	entry.PointsPerInch = d.pointsPerInch
	entry.DPI = d.dpi
	if z.current != d.id {
		z.current = d.id
		entry.LastUsed = time.Now().UnixNano()
	}
	if entry == z.history[d.id] {
		return nil
	}
	z.history[d.id] = entry
	if z.persist {
		return config.SaveZoom(z.history)
	}
	return nil
}

func (a *app) updateZoom(steps int, reset bool) {
	c := ui.Current()
	current := ui.Untrack(c.Zoom)
	percent := int(current*100 + 0.5)
	var d zoomDisplay
	if a.zoom.locate != nil {
		d = a.zoom.locate()
	}
	if d.id != "" {
		percent = a.zoom.preferred(d, percent)
	} else if steps == 0 && !reset {
		return
	}
	if reset {
		percent = 100
	} else {
		percent = min(config.MaxZoom, max(config.MinZoom, percent+10*steps))
	}
	if d.id != "" {
		if err := a.zoom.remember(d, percent); err != nil {
			a.actionErr = err.Error()
			a.changed()
		}
	}
	if zoom := float32(percent) / 100; zoom != current {
		c.SetZoom(zoom)
	}
}
