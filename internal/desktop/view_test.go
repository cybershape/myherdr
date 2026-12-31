package desktop

import (
	"os"
	"strings"
	"testing"
	"time"

	"myherdr/internal/config"
	"myherdr/internal/core"

	"github.com/egoist/mygo/ui"
)

func TestWindowZoom(t *testing.T) {
	a := newApp(config.Config{Fonts: config.DefaultFonts()})
	defer a.shutdown()
	sidebarFixture(a)
	v := ui.NewTester(a.view, 1280, 860)
	defer v.Close()
	check := func(scale float32) {
		t.Helper()
		v.Frame()
		row, ok := v.Find("本机 / myherdr")
		if !ok || row.H < 30*scale-1 || row.H > 30*scale+1 {
			t.Fatalf("sidebar row at %g: %v", scale, row)
		}
	}
	check(1)
	v.Key(ui.Cmd|ui.Shift, ui.KeyEqual)
	check(1.1)
	v.Key(ui.Cmd, ui.KeyEqual)
	check(1.2)
	v.Key(ui.Cmd, ui.KeyMinus)
	check(1.1)
	v.Key(ui.Cmd, ui.KeyComma)
	if err := v.Click("hc 路径"); err != nil {
		t.Fatal(err)
	}
	v.Key(ui.Cmd, ui.Key0)
	if err := v.Click("取消"); err != nil {
		t.Fatal(err)
	}
	check(1)
	for range 6 {
		v.Key(ui.Cmd, ui.KeyMinus)
	}
	check(0.7)
	for range 15 {
		v.Key(ui.Cmd, ui.KeyEqual)
	}
	check(2)
	v.Resize(650, 400)
	v.Frame()
	if button, ok := v.Find("新建终端"); !ok || button.X+button.W > 650 {
		t.Fatalf("zoom pushed new terminal button outside the window: %v", button)
	}
	v.Key(ui.Cmd, ui.Key0)
	check(1)
	if a.fonts.Peek() != config.DefaultFonts() {
		t.Fatal("zoom changed configured font sizes")
	}
}

func TestSidebarNavigation(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(config.Config{HC: exe, Fonts: config.DefaultFonts()})
	sidebarFixture(a)
	v := ui.NewTester(a.view, 1100, 740)
	defer v.Close()
	defer a.shutdown()
	step := func(mods ui.Modifiers, key ui.Key, want string) {
		t.Helper()
		v.KeyPress(mods, key)
		if p := a.active.Peek(); p == nil || p.Address != want {
			t.Fatalf("expected %s after %v + %v, got %v", want, mods, key, p)
		}
	}
	for _, mods := range []ui.Modifiers{ui.Cmd, ui.Cmd | ui.Shift} {
		for _, id := range []string{"t1", "t6", "t7", "t2", "t5", "t4", "dev/t1"} {
			step(mods, ui.KeyBracketRight, id)
		}
		step(mods, ui.KeyBracketRight, "t1")
		step(mods, ui.KeyBracketLeft, "dev/t1")
	}
	if err := v.Click("Fold 本机 / myherdr"); err != nil {
		t.Fatal(err)
	}
	step(ui.Cmd|ui.Shift, ui.KeyBracketRight, "t4")
	v.KeyPress(ui.Cmd, ui.KeyB)
	step(ui.Cmd, ui.KeyBracketLeft, "dev/t1")
	step(ui.Cmd|ui.Shift, ui.KeyBracketLeft, "t4")
	a.unavailable["dev"] = true
	a.changed()
	v.Frame()
	step(ui.Cmd, ui.KeyBracketRight, "t4")
	if a.actionErr != "" {
		t.Fatal(a.actionErr)
	}
}

func TestWatchReconnectWithoutRefresh(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_CORE", "1")
	t.Setenv("MYHERDR_FAKE_DROP", "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(config.Config{HC: exe})
	defer a.shutdown()
	posts := make(chan func(), 8)
	a.post = func(fn func()) {
		select {
		case posts <- fn:
		case <-a.ctx.Done():
		}
	}
	a.watch()
	deadline := time.After(10 * time.Second)
	for a.terminalRevision < 4 {
		select {
		case fn := <-posts:
			fn()
		case <-deadline:
			t.Fatalf("only %d events before timeout", a.terminalRevision)
		}
	}
	if got := a.inventory.Terminals[1]; got.Address != "t2" || a.program(got).State != "working" {
		t.Fatal(got)
	}
}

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
	v := ui.NewTester(a.view, 940, 560)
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
	if !v.HasText("本地开发") || !v.HasText("远程服务") || !v.HasText("worker") || !v.HasText("This computer") {
		t.Fatal(v.Texts())
	}
	wait(func() bool { return a.inventory.Terminals[1].Status.State == "working" })
	if v.HasText("等待授权") {
		t.Fatal("secondary record replaced main status")
	}
	click("Fold 本机 / 本地开发")
	if v.HasText("shell") || v.HasText("worker") || !v.HasText("remote") {
		t.Fatal("collapsing a space should only hide its own terminals", v.Texts())
	}
	a.refresh()
	wait(func() bool { return !a.refreshing })
	if v.HasText("worker") {
		t.Fatal("refresh expanded a collapsed space")
	}
	click("Fold 本机 / 本地开发")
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
	bounds, ok := v.Find("Pane t1")
	if !ok || bounds.Y != 8 || bounds.H != 560-16 {
		t.Fatalf("terminal should occupy the full padded height: %v", bounds)
	}
	for _, label := range []string{"切换 t1", "关闭标签 t1", "在当前机器新建终端", "本机/t1"} {
		if _, found := v.Find(label); found {
			t.Fatalf("unexpected terminal chrome: %s", label)
		}
	}
	status := func(state string) {
		a.onEvent(core.Event{Type: "status", Terminal: "t1", Data: core.Session{Status: core.ProgramStatus{State: state, App: "agent"}}})
		v.Frame()
	}
	status("working")
	if !strings.Contains(a.details(first.Session), "agent 工作中") || v.HasText("agent 工作中") {
		t.Fatal(v.Texts())
	}
	a.setWindowActive(false)
	status("done")
	if !strings.Contains(a.details(first.Session), "agent 已完成") {
		t.Fatal(v.Texts())
	}
	a.setWindowActive(true)
	v.Frame()
	if !strings.Contains(a.details(first.Session), "agent 空闲") || v.HasText("已完成") {
		t.Fatal(v.Texts())
	}
	status("")
	first.term.Feed([]byte("\x1b]52;c;Y29waWVk\a"))
	v.Frame()
	if v.Clipboard() != "" {
		t.Fatal("unexpected clipboard write")
	}
	first.term.Send([]byte("\x1b]0;项目标题\a\x1b]7;file://host/tmp/my%20repo\x1b\\\x1b]9;4;1;42\a"))
	wait(func() bool {
		return v.HasText("项目标题") && strings.Contains(a.details(first.Session), "/tmp/my repo") && first.progress == "42%"
	})
	first.term.Send([]byte("\x1b]9;4;0;\a\x1b]2;测试标题\x1b\\\x1b]9;构建完成\a"))
	wait(func() bool { return v.HasText("测试标题") && v.HasText("构建完成") && first.progress == "" })
	click("关闭通知")
	first.term.Send([]byte("\x1b]133;C\a"))
	wait(func() bool { return strings.Contains(a.details(first.Session), "命令执行中") })
	first.term.Send([]byte("\x1b]133;D;7\a\x1b]777;notify;测试;执行失败\x1b\\"))
	wait(func() bool { return v.HasText("测试 执行失败") })
	click("关闭通知")
	wait(func() bool { return strings.Contains(a.details(first.Session), "退出码 7") })
	a.clipboardWrite = true
	click("dev/t1")
	wait(func() bool {
		return a.active.Peek() != nil && strings.Contains(a.active.Peek().term.Text(), "connected to dev/t1")
	})
	before := a.active.Peek()
	before.term.Feed([]byte("\x1b]52;c;Y29waWVk\a"))
	v.Frame()
	if v.Clipboard() != "copied" {
		t.Fatal("missing opt-in clipboard write")
	}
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
	a.onEvent(core.Event{Type: "lost", Terminal: "t1"})
	a.onEvent(core.Event{Type: "restarted", Terminal: "t1", Data: core.Session{Address: "t1", Keep: true, PID: 82}})
	if first == a.find("t1") || a.active.Peek().Address != "dev/t1" || len(a.tabs) != 2 {
		t.Fatal("background recovery changed active tab or failed")
	}
	first = a.find("t1")
	v.Frame()
	v.KeyPress(ui.Cmd|ui.Shift, ui.KeyBracketRight)
	wait(func() bool { return strings.Contains(first.term.Text(), "connected to t1") })
	click("t1")
	if a.active.Peek() != first || len(a.tabs) != 2 {
		t.Fatal("duplicate session")
	}
	v.KeyPress(ui.Cmd, ui.KeyW)
	if len(a.tabs) != 1 || a.active.Peek().Address != "dev/t1" {
		t.Fatal("wrong tab after close")
	}
	click("New space here dev")
	wait(func() bool { return len(a.tabs) == 2 && a.active.Peek().Address == "dev/t2" })
	v.KeyPress(ui.Cmd, ui.KeyW)
	if len(a.tabs) != 1 {
		t.Fatal("close shortcut")
	}
	v.KeyPress(ui.Cmd, ui.KeyW)
	if len(a.tabs) != 0 || !v.HasText("选择左侧会话打开终端") {
		t.Fatal("empty state")
	}
	wait(func() bool { return !a.refreshing })
	short := core.Session{Address: "t9", State: "live"}
	a.onEvent(core.Event{Type: "created", Terminal: short.Address, Data: short})
	a.open(short)
	pane := a.find(short.Address)
	wait(func() bool { return strings.Contains(pane.term.Text(), "connected to t9") })
	pane.term.Send([]byte("drop"))
	wait(func() bool { return a.find(short.Address) == nil && a.active.Peek() == nil })
	if len(a.tabs) != 0 || !v.HasText("选择左侧会话打开终端") {
		t.Fatal("missing exit event left a disconnected tab", v.Texts())
	}
}
