package desktop

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func init() {
	readPanel = func(id int64) panelInfo {
		return readMacPanel()(uint32(id))
	}
}

var readMacPanel = sync.OnceValue(func() func(uint32) panelInfo {
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return func(uint32) panelInfo { return panelInfo{} }
	}
	var createUUID func(uint32) uintptr
	if cs, err := purego.Dlopen("/System/Library/Frameworks/ColorSync.framework/ColorSync", purego.RTLD_LAZY|purego.RTLD_LOCAL); err == nil {
		purego.RegisterLibFunc(&createUUID, cs, "CGDisplayCreateUUIDFromDisplayID")
	}
	var uuidString func(uintptr, uintptr) objc.ID
	var release func(uintptr)
	var screenSize func(uint32) struct{ Width, Height float64 }
	var copyModes func(uint32, uintptr) uintptr
	var count func(uintptr) int
	var modeAt func(uintptr, int) uintptr
	var flags func(uintptr) uint32
	var pixelWidth, pixelHeight func(uintptr) int
	purego.RegisterLibFunc(&uuidString, cg, "CFUUIDCreateString")
	purego.RegisterLibFunc(&release, cg, "CFRelease")
	purego.RegisterLibFunc(&screenSize, cg, "CGDisplayScreenSize")
	purego.RegisterLibFunc(&copyModes, cg, "CGDisplayCopyAllDisplayModes")
	purego.RegisterLibFunc(&count, cg, "CFArrayGetCount")
	purego.RegisterLibFunc(&modeAt, cg, "CFArrayGetValueAtIndex")
	purego.RegisterLibFunc(&flags, cg, "CGDisplayModeGetIOFlags")
	purego.RegisterLibFunc(&pixelWidth, cg, "CGDisplayModeGetPixelWidth")
	purego.RegisterLibFunc(&pixelHeight, cg, "CGDisplayModeGetPixelHeight")
	return func(id uint32) panelInfo {
		size := screenSize(id)
		panel := panelInfo{widthMM: size.Width, heightMM: size.Height}
		if createUUID != nil {
			if uuid := createUUID(id); uuid != 0 {
				defer release(uuid)
				if text := uuidString(0, uuid); text != 0 {
					defer release(uintptr(text))
					panel.uuid = objc.Send[string](text, objc.RegisterName("UTF8String"))
				}
			}
		}
		modes := copyModes(id, 0)
		if modes == 0 {
			return panel
		}
		defer release(modes)
		const nativeFlag = 0x02000000
		const stretchedFlag = 0x00000800
		for i := range count(modes) {
			mode := modeAt(modes, i)
			if flags(mode)&(nativeFlag|stretchedFlag) != nativeFlag {
				continue
			}
			w, h := pixelWidth(mode), pixelHeight(mode)
			if w <= 0 || h <= 0 {
				continue
			}
			if panel.pixelWidth != 0 && (w != panel.pixelWidth || h != panel.pixelHeight) {
				panel.pixelWidth, panel.pixelHeight = 0, 0
				break
			}
			panel.pixelWidth, panel.pixelHeight = w, h
		}
		return panel
	}
})
