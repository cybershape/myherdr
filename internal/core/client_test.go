package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"myherdr/internal/core/protocol"
)

func TestResolveHC(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	local := filepath.Join(home, ".local", "bin", "hc")
	other := filepath.Join(home, "other bin", "hc")
	t.Setenv("PATH", filepath.Dir(other))
	for _, path := range []string{local, other} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	check := func(value, want string) {
		t.Helper()
		if got, err := ResolveHC(value); err != nil || got != want {
			t.Fatalf("ResolveHC(%q) = %q, %v, want %q", value, got, err, want)
		}
	}
	check("", local)
	check("hc", local)
	check("~/other bin/hc", other)
	check(other, other)
	if err := os.Chmod(local, 0600); err != nil {
		t.Fatal(err)
	}
	check("", other)
	for _, value := range []string{local, home, "~/missing"} {
		if _, err := ResolveHC(value); err == nil {
			t.Fatalf("accepted %q", value)
		}
	}
	t.Setenv("PATH", "")
	if _, err := ResolveHC(""); err == nil {
		t.Fatal("no executable found but no error returned")
	}
}

func TestLiveObserve(t *testing.T) {
	if os.Getenv("MYHERDR_TEST_CORE") != "1" {
		t.Skip("requires an existing core")
	}
	c := Client{HC: "hc"}
	list, err := c.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d machines, %d live terminals", len(list.Machines)+1, len(list.Terminals))
	seen := map[bool]bool{}
	for _, item := range list.Terminals {
		remote := item.Host() != ""
		if seen[remote] {
			continue
		}
		seen[remote] = true
		t.Run(fmt.Sprintf("remote=%t", remote), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			var result struct{ Channel uint32 }
			w, err := c.connect(ctx, "terminal.attach", map[string]any{"terminal": item.Address, "cols": 80, "rows": 24, "observe": true, "history": 0}, &result)
			if err != nil {
				t.Fatal(err)
			}
			ch, kind, p, err := w.Receive()
			if err != nil || ch != result.Channel || kind != protocol.Data || len(p) == 0 {
				t.Fatalf("first frame channel=%d kind=%d size=%d err=%v", ch, kind, len(p), err)
			}
			if err = w.Send(ch, protocol.Close, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}
