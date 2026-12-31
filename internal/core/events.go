package core

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"time"

	"myherdr/internal/core/protocol"
)

type Event struct {
	Seq            uint64
	Type, Terminal string
	Data           Session
	Terminals      []Session
}

func (c Client) Watch(parent context.Context, emit func(Event)) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	deadline := time.AfterFunc(15*time.Second, cancel)
	var snapshot struct {
		Channel   uint32
		Seq       uint64
		Terminals []Session
	}
	w, err := c.connect(ctx, "events.subscribe", struct{}{}, &snapshot)
	deadline.Stop()
	if err != nil {
		return err
	}
	if snapshot.Channel == 0 {
		return errors.New("Core did not assign an event channel")
	}
	var credit [4]byte
	binary.LittleEndian.PutUint32(credit[:], 1<<20)
	if err := w.Send(snapshot.Channel, protocol.Credit, credit[:]); err != nil {
		return err
	}
	emit(Event{Type: "snapshot", Seq: snapshot.Seq, Terminals: snapshot.Terminals})
	r := &channelReader{wire: w, channel: snapshot.Channel}
	watchdog := time.AfterFunc(40*time.Second, cancel)
	defer watchdog.Stop()
	return readEvents(r, snapshot.Seq, emit, watchdog)
}

func readEvents(r *channelReader, seq uint64, emit func(Event), watchdog *time.Timer) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 32<<20)
	for lines.Scan() {
		if watchdog != nil {
			watchdog.Reset(40 * time.Second)
		}
		var msg struct {
			Method string
			Params struct {
				Seq            uint64
				Type, Terminal string
				Data           json.RawMessage
				Terminals      []Session
			}
		}
		if err := json.Unmarshal(lines.Bytes(), &msg); err != nil {
			return err
		}
		p := msg.Params
		e := Event{Seq: p.Seq, Type: p.Type, Terminal: p.Terminal, Terminals: p.Terminals}
		switch msg.Method {
		case "missed":
			e.Type = "snapshot"
		case "event":
			if e.Seq <= seq {
				continue
			}
			switch e.Type {
			case "status", "turn", "title", "keep", "restarted", "created", "foreground":
				if err := json.Unmarshal(p.Data, &e.Data); err != nil {
					return err
				}
			case "labels":
				var change struct {
					Labels map[string]string
					Record *Session
				}
				if err := json.Unmarshal(p.Data, &change); err != nil {
					return err
				}
				e.Data.Labels = change.Labels
				if change.Record != nil {
					e.Type, e.Data = "record", *change.Record
				}
			case "lost", "finished", "removed", "doc":
			default:
				continue
			}
		default:
			continue
		}
		seq = e.Seq
		emit(e)
	}
	return lines.Err()
}
