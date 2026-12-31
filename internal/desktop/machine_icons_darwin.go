package desktop

import (
	"bytes"
	"image"
	"image/draw"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/tiff"
)

func init() {
	symbols := sync.OnceValue(func() map[string]*ui.Bitmap {
		if objc.GetClass("NSImage") == 0 {
			if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
				return nil
			}
		}
		icons := make(map[string]*ui.Bitmap, len(machineIcons))
		for _, icon := range machineIcons {
			icons[icon.key] = loadMachineSymbol(icon.key)
		}
		return icons
	})
	systemMachineIcon = func(key string) *ui.Bitmap { return symbols()[key] }
}

func loadMachineSymbol(key string) *ui.Bitmap {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sel := objc.RegisterName
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	images := objc.ID(objc.GetClass("NSImage"))
	lookup := sel("imageWithSystemSymbolName:accessibilityDescription:")
	if !objc.Send[bool](images, sel("respondsToSelector:"), lookup) {
		return nil
	}
	name := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), key)
	symbol := images.Send(lookup, name, objc.ID(0))
	if symbol == 0 {
		return nil
	}
	config := objc.ID(objc.GetClass("NSImageSymbolConfiguration")).Send(sel("configurationWithPointSize:weight:"), float64(48), float64(0))
	data := symbol.Send(sel("imageWithSymbolConfiguration:"), config).Send(sel("TIFFRepresentation"))
	b := unsafe.Slice(objc.Send[*byte](data, sel("bytes")), int(data.Send(sel("length"))))
	img, err := tiff.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	mask := image.NewAlpha(img.Bounds())
	draw.Draw(mask, mask.Bounds(), img, img.Bounds().Min, draw.Src)
	return ui.NewBitmap(mask)
}
