package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"myherdr/internal/core/protocol"
)

func TestMain(m *testing.M) {
	if os.Getenv("MYHERDR_FAKE_MACHINE_CORE") != "1" {
		os.Exit(m.Run())
	}
	switch {
	case slices.Equal(os.Args[1:], []string{"server", "status", "--json"}):
		fmt.Println(`{"pid":1}`)
	case slices.Equal(os.Args[1:], []string{"connect"}):
		fakeMachineCore()
	default:
		os.Exit(1)
	}
}

func fakeMachineCore() {
	reader := bufio.NewReader(os.Stdin)
	if _, err := reader.ReadBytes('\n'); err != nil {
		return
	}
	fmt.Println(`{"result":{}}`)
	w := protocol.New(reader, os.Stdout)
	ch, kind, data, err := w.Receive()
	var req struct {
		Method string
		Params map[string]string
	}
	if err != nil || ch != 0 || kind != protocol.Data || json.Unmarshal(data, &req) != nil {
		return
	}
	var reply string
	switch {
	case req.Method == "machine.add" && maps.Equal(req.Params, map[string]string{"target": "dev@host"}):
		reply = `{"result":{"id":"m1","target":"dev@host","name":"host","state":"connected","via":true}}`
	case req.Method == "machine.add" && maps.Equal(req.Params, map[string]string{"target": `dev@host; $(echo "x")`, "name": "开发机"}):
		reply = `{"result":{"id":"m2","name":"开发机"}}`
	case req.Method == "machine.rename" && maps.Equal(req.Params, map[string]string{"machine": "host", "new_name": "dev"}):
		reply = `{"result":{"id":"m1","name":"dev","target":"dev@host","via":true}}`
	case req.Method == "machine.rm" && maps.Equal(req.Params, map[string]string{"machine": "dev"}):
		reply = `{"result":{"removed":"dev"}}`
	case req.Method == "machine.add" && req.Params["target"] == "slow":
		w.Receive()
		return
	case req.Method == "machine.add" && req.Params["target"] == "offline":
		reply = `{"error":{"message":"connection refused"}}`
	case req.Params["target"] == "empty" || req.Params["machine"] == "empty":
		reply = `{"result":{}}`
	default:
		reply = `{"error":{"message":"unexpected machine request"}}`
	}
	w.Send(0, protocol.Data, []byte(reply))
}

func TestMachineRPC(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_MACHINE_CORE", "1")
	c := Client{HC: os.Args[0]}
	ctx := t.Context()
	machine, err := c.AddMachine(ctx, "dev@host", "")
	if err != nil || machine != (Machine{ID: "m1", Name: "host", Target: "dev@host", State: "connected", Via: true}) {
		t.Fatalf("AddMachine = %+v, %v", machine, err)
	}
	machine, err = c.AddMachine(ctx, `dev@host; $(echo "x")`, "开发机")
	if err != nil || machine.Name != "开发机" {
		t.Fatalf("AddMachine with name = %+v, %v", machine, err)
	}
	machine, err = c.RenameMachine(ctx, "host", "dev")
	if err != nil || machine != (Machine{ID: "m1", Name: "dev", Target: "dev@host", Via: true}) {
		t.Fatalf("RenameMachine = %+v, %v", machine, err)
	}
	if err := c.RemoveMachine(ctx, "dev"); err != nil {
		t.Fatal(err)
	}
}

func TestAddMachineErrors(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_MACHINE_CORE", "1")
	c := Client{HC: os.Args[0]}
	machine, err := c.AddMachine(t.Context(), "offline", "")
	if err == nil || !strings.Contains(err.Error(), "connection refused") || machine != (Machine{}) {
		t.Fatalf("AddMachine offline = %+v, %v", machine, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	machine, err = c.AddMachine(ctx, "slow", "")
	if !errors.Is(err, context.DeadlineExceeded) || machine != (Machine{}) {
		t.Fatalf("AddMachine timeout = %+v, %v", machine, err)
	}
}

func TestMachineEmptyResults(t *testing.T) {
	t.Setenv("MYHERDR_FAKE_MACHINE_CORE", "1")
	c := Client{HC: os.Args[0]}
	if _, err := c.AddMachine(t.Context(), "empty", ""); err == nil {
		t.Error("AddMachine accepted an empty result")
	}
	if _, err := c.RenameMachine(t.Context(), "empty", "dev"); err == nil {
		t.Error("RenameMachine accepted an empty result")
	}
	if err := c.RemoveMachine(t.Context(), "empty"); err == nil {
		t.Error("RemoveMachine accepted an empty result")
	}
}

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
