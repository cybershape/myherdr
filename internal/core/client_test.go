package core

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"myherdr/internal/core/protocol"
)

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
