package desktop

import (
	"os"
	"strings"
	"testing"
	"time"

	"myherdr/internal/config"

	"github.com/egoist/mygo/ui"
)

func TestWorkspace(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HC = exe
	a := newApp(cfg)
	v := ui.NewTester(func() { a.post = ui.Current().Post; a.view() }, 940, 560)
	defer v.Close()
	defer a.shutdown()
	wait := func(test func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for !test() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out: %v, %s %s", v.Texts(), a.actionErr, a.listErr)
			}
			time.Sleep(10 * time.Millisecond)
			v.Frame()
		}
	}
	click := func(text string) {
		t.Helper()
		if err := v.Click(text); err != nil {
			t.Fatal(err)
		}
	}
	a.refresh()
	wait(func() bool { return !a.refreshing })
	if !v.HasText("remote") {
		t.Fatal(v.Texts())
	}
	click("dev")
	if v.HasText("remote") {
		t.Fatal("remote tree did not collapse")
	}
	click("dev")
	click("t1")
	wait(func() bool {
		return a.active.Peek() != nil && strings.Contains(a.active.Peek().term.Text(), "connected to t1")
	})
	first := a.active.Peek()
	click("dev/t1")
	wait(func() bool {
		return a.active.Peek() != nil && strings.Contains(a.active.Peek().term.Text(), "connected to dev/t1")
	})
	before := a.active.Peek()
	_, rows := before.term.Size()
	v.KeyPress(ui.Cmd, ui.KeyComma)
	click("增大终端字体")
	click("增大终端字体")
	click("保存")
	wait(func() bool { _, now := before.term.Size(); return now < rows })
	if a.active.Peek() != before || a.fonts.Peek().TerminalSize != 16 {
		t.Fatal("terminal not updated in place")
	}
	v.Type("a")
	wait(func() bool { return strings.Contains(a.active.Peek().term.Text(), "$ a") })
	remote := a.active.Peek()
	remote.term.Send([]byte("drop"))
	wait(func() bool { return remote.disconnected })
	click("重新连接")
	wait(func() bool {
		return a.active.Peek() != remote && strings.Contains(a.active.Peek().term.Text(), "connected to dev/t1")
	})
	if len(a.tabs) != 2 {
		t.Fatal("reconnect duplicated the tab")
	}
	v.Type("你好")
	wait(func() bool { return strings.Contains(a.active.Peek().term.Text(), "$ 你好") })
	click("切换 t1")
	click("t1")
	if a.active.Peek() != first || len(a.tabs) != 2 {
		t.Fatal("duplicate session")
	}
	click("关闭标签 t1")
	if len(a.tabs) != 1 || a.active.Peek().Address != "dev/t1" {
		t.Fatal("wrong tab after close")
	}
	click("在dev新建终端")
	wait(func() bool { return len(a.tabs) == 2 && a.active.Peek().Address == "dev/t2" })
	v.KeyPress(ui.Cmd, ui.KeyW)
	if len(a.tabs) != 1 {
		t.Fatal("close shortcut")
	}
	click("关闭标签 dev/t1")
	if len(a.tabs) != 0 || !v.HasText("选择左侧会话打开终端") {
		t.Fatal("empty state")
	}
}
