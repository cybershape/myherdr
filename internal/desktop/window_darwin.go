package desktop

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func init() {
	bindWindowButtons = func(w *mygo.Window, hidden *ui.Signal[bool]) {
		update := func() {
			window := objc.ID(w.NativeHandle())
			for button := range 3 {
				control := window.Send(objc.RegisterName("standardWindowButton:"), button)
				control.Send(objc.RegisterName("setHidden:"), hidden.Peek())
			}
		}
		ui.Watch(hidden.Get, func(_, _ bool) { update() })
		w.OnEnterFullScreen(update)
		w.OnLeaveFullScreen(update)
	}
}
