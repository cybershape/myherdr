package desktop

import (
	"testing"

	"github.com/ebitengine/purego"
)

func TestMacDisplayInfo(t *testing.T) {
	var mainDisplay func() uint32
	purego.RegisterLibFunc(&mainDisplay, purego.RTLD_DEFAULT, "CGMainDisplayID")
	id := int64(mainDisplay())
	if id == 0 {
		t.Skip("no active display")
	}
	panel := readPanel(id)
	if panel != readPanel(id) {
		t.Fatal("display metadata changed between reads")
	}
	var builtIn func(uint32) bool
	purego.RegisterLibFunc(&builtIn, purego.RTLD_DEFAULT, "CGDisplayIsBuiltin")
	if (builtIn(uint32(id)) || panel.uuid != "") && len(panel.uuid) != 36 {
		t.Fatal("invalid display UUID")
	}
	t.Logf("UUID available: %t, size: %.1f x %.1f mm, native pixels: %d x %d", panel.uuid != "", panel.widthMM, panel.heightMM, panel.pixelWidth, panel.pixelHeight)
}
