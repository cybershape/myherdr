package desktop

import (
	"log"
	"strconv"
	"time"

	"myherdr/internal/core"
)

type attention struct {
	word    string
	shared  bool
	turn    uint64
	unread  bool
	looked  bool
	pending bool
}

func (a *app) observe(item core.Session) {
	if item.Status.State == "" {
		delete(a.attention, item.Address)
		return
	}
	prev := a.attention[item.Address]
	next := prev
	next.word, next.turn = item.Status.State, item.Turn
	seen, err := strconv.ParseUint(item.Labels["herdr.seen"], 10, 64)
	next.shared = err == nil
	if next.turn != prev.turn {
		next.looked, next.pending = false, false
	}
	if next.shared {
		if seen >= next.turn {
			next.pending = false
		}
		next.unread = next.turn > seen && !next.pending
	} else if next.word != prev.word {
		switch next.word {
		case "working", "blocked", "error":
			next.unread = false
		default:
			next.unread = prev.unread || prev.word == "working" || prev.word == "blocked" || prev.word == "error"
		}
	}
	a.attention[item.Address] = next
	a.markVisible(item.Address)
}

func (a *app) markVisible(address string) {
	state := a.attention[address]
	p, active := a.find(address), a.active.Peek()
	if !a.windowActive || active == nil || p == nil || p.owner != active.owner || !p.ready || p.disconnected || p.lost || !p.view.Valid() {
		state.looked = false
		a.attention[address] = state
		return
	}
	if !state.looked {
		state.looked = true
		if !state.pending && (!state.shared || state.unread) {
			state.pending = true
			a.writeSeen(address, state.turn)
		}
	}
	if state.pending || !state.shared {
		state.unread = false
	}
	a.attention[address] = state
}

func (a *app) syncSeen() {
	if a.ctx.Err() != nil {
		return
	}
	changed := false
	for address, state := range a.attention {
		a.markVisible(address)
		changed = changed || state.unread != a.attention[address].unread
	}
	if changed {
		a.changed()
	}
}

func (a *app) setWindowActive(active bool) {
	a.windowActive = active
	a.syncSeen()
}

func (a *app) writeSeen(address string, turn uint64) {
	client, previous := a.client, a.seenWrites[address]
	done := make(chan struct{})
	a.seenWrites[address] = done
	go func() {
		if previous != nil {
			<-previous
		}
		if a.ctx.Err() != nil {
			close(done)
			return
		}
		err := client.MarkSeen(a.ctx, address, turn)
		close(done)
		a.post(func() {
			if a.ctx.Err() != nil || a.seenWrites[address] != done {
				return
			}
			delete(a.seenWrites, address)
			if err != nil {
				log.Printf("Failed to sync read status for %s: %v", address, err)
				if state := a.attention[address]; state.turn == turn && state.pending {
					state.looked, state.pending = false, false
					state.unread = state.shared
					a.attention[address] = state
					a.changed()
				}
			}
		})
	}()
}

func (a *app) flushSeen() {
	if len(a.seenWrites) == 0 {
		return
	}
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for _, done := range a.seenWrites {
		select {
		case <-done:
		case <-deadline.C:
			return
		}
	}
}
