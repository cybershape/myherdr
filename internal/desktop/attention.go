package desktop

import (
	"strconv"

	"myherdr/internal/core"
)

type attention struct {
	word, label string
	turn        uint64
	unread      bool
}

func (a *app) observe(item core.Session) {
	if item.Status.State == "" {
		delete(a.attention, item.Address)
		return
	}
	prev, known := a.attention[item.Address]
	next := attention{word: item.Status.State, turn: item.Turn, label: item.Labels["herdr.seen"], unread: prev.unread}
	if seen, err := strconv.ParseUint(next.label, 10, 64); err == nil {
		if !known || next.turn != prev.turn || next.label != prev.label {
			next.unread = next.turn > seen
		}
	} else if next.word != prev.word {
		switch next.word {
		case "working", "blocked", "error":
			next.unread = false
		default:
			next.unread = prev.unread || prev.word == "working" || prev.word == "blocked" || prev.word == "error"
		}
	}
	if t := a.active.Peek(); a.windowActive && t != nil && t.Address == item.Address && !t.disconnected {
		next.unread = false
	}
	a.attention[item.Address] = next
}

func (a *app) markSeen(address string) {
	if state := a.attention[address]; state.unread {
		state.unread = false
		a.attention[address] = state
		a.changed()
	}
}

func (a *app) setWindowActive(active bool) {
	a.windowActive = active
	if t := a.active.Peek(); active && t != nil && !t.disconnected {
		a.markSeen(t.Address)
	}
}
