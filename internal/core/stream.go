package core

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	"myherdr/internal/core/protocol"
)

type AttachOptions struct {
	History    int
	Background string
	Foreground string
	CanRepaint func() bool
}

type Stream struct {
	ctx     context.Context
	cancel  context.CancelFunc
	client  Client
	options AttachOptions
	address string
	ready   chan struct{}
	channelReader
	err         error
	mu          sync.Mutex
	grid        gridSize
	paintCols   int
	timer       *time.Timer
	request     int
	replacement uint32
}

type gridSize struct{ cols, rows, width, height int }

type channelReader struct {
	wire    *protocol.Wire
	channel uint32
	pending []byte
	prefix  []byte
	other   func(uint32, byte, []byte) error
}

func (c Client) NewStream(parent context.Context, address string, options AttachOptions) *Stream {
	ctx, cancel := context.WithCancel(parent)
	return &Stream{ctx: ctx, cancel: cancel, client: c, options: options, address: address, ready: make(chan struct{})}
}

func (s *Stream) AttachError() error {
	select {
	case <-s.ready:
		return s.err
	default:
		return nil
	}
}

func (s *Stream) SetColors(background, foreground string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.options.Background, s.options.Foreground = background, foreground
}

func (s *Stream) attachParams() map[string]any {
	return map[string]any{
		"terminal": s.address, "cols": s.grid.cols, "rows": s.grid.rows, "history": s.options.History,
		"display": map[string]any{"cell": [2]int{s.grid.width, s.grid.height}, "bg": s.options.Background, "fg": s.options.Foreground},
	}
}

func (s *Stream) ResizePixels(cols, rows, width, height int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.grid = gridSize{cols, rows, width, height}
	if s.wire == nil {
		if s.err != nil {
			return s.err
		}
		timeout := time.AfterFunc(15*time.Second, s.cancel)
		defer timeout.Stop()
		defer close(s.ready)
		var result struct{ Channel uint32 }
		s.wire, s.err = s.client.connect(s.ctx, "terminal.attach", s.attachParams(), &result)
		s.channel = result.Channel
		s.paintCols = cols
		s.other = s.receivePaint
		if s.err == nil && s.channel == 0 {
			s.err = errors.New("Core did not assign a terminal channel")
			s.wire = nil
		}
		return s.err
	}
	var size [4]byte
	binary.LittleEndian.PutUint16(size[:], uint16(cols))
	binary.LittleEndian.PutUint16(size[2:], uint16(rows))
	if err := s.wire.Send(s.channel, protocol.Resize, size[:]); err != nil {
		return err
	}
	s.request = 0
	if s.timer != nil {
		s.timer.Stop()
	}
	if s.replacement != 0 {
		s.wire.Send(s.replacement, protocol.Close, nil)
		s.replacement = 0
	}
	if s.options.CanRepaint != nil && cols != s.paintCols {
		grid := s.grid
		s.timer = time.AfterFunc(180*time.Millisecond, func() { s.requestPaint(grid) })
	}
	return nil
}

func (s *Stream) requestPaint(grid gridSize) {
	if s.ctx.Err() != nil || !s.options.CanRepaint() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil || s.grid != grid || s.request != 0 || s.replacement != 0 || grid.cols == s.paintCols {
		return
	}
	id, err := s.wire.BeginRequest("terminal.attach", s.attachParams())
	if err == nil {
		s.request = id
	}
}

func (s *Stream) receivePaint(ch uint32, kind byte, p []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch == 0 && kind == protocol.Data {
		var reply struct {
			ID     int
			Result struct {
				Channel  uint32
				Terminal struct{ Cols, Rows int }
			}
		}
		if json.Unmarshal(p, &reply) != nil || reply.ID == 0 {
			return nil
		}
		candidate := reply.Result.Channel
		current := reply.ID == s.request
		if current {
			s.request = 0
		}
		if candidate == 0 || candidate == s.channel {
			return nil
		}
		grid := reply.Result.Terminal
		if !current || (grid.Cols > 0 && grid.Cols != s.grid.cols) || (grid.Rows > 0 && grid.Rows != s.grid.rows) {
			return s.wire.Send(candidate, protocol.Close, nil)
		}
		s.replacement = candidate
		return nil
	}
	if ch == 0 || ch != s.replacement {
		return nil
	}
	if kind == protocol.Close {
		s.replacement = 0
		return nil
	}
	if kind != protocol.Data || len(p) == 0 {
		return nil
	}
	s.replacement = 0
	if !s.options.CanRepaint() {
		return s.wire.Send(ch, protocol.Close, nil)
	}
	old := s.channel
	s.channel = ch
	s.paintCols = s.grid.cols
	s.prefix = []byte("\x18\x1b[3J")
	s.pending = p
	return s.wire.Send(old, protocol.Close, nil)
}

func (s *Stream) wait() error {
	select {
	case <-s.ready:
		return s.err
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func (s *Stream) Read(buf []byte) (int, error) {
	if err := s.wait(); err != nil {
		return 0, err
	}
	return s.channelReader.Read(buf)
}

func (s *channelReader) Read(buf []byte) (int, error) {
	for len(s.pending) == 0 {
		ch, kind, p, err := s.wire.Receive()
		if err != nil {
			return 0, err
		}
		if ch != s.channel {
			if s.other != nil {
				if err := s.other(ch, kind, p); err != nil {
					return 0, err
				}
			}
			continue
		}
		switch kind {
		case protocol.Close:
			return 0, io.EOF
		case protocol.Data:
			s.pending = p
		}
	}
	if len(s.prefix) > 0 {
		n := copy(buf, s.prefix)
		s.prefix = s.prefix[n:]
		return n, nil
	}
	n := copy(buf, s.pending)
	s.pending = s.pending[n:]
	var credit [4]byte
	binary.LittleEndian.PutUint32(credit[:], uint32(n))
	return n, s.wire.Send(s.channel, protocol.Credit, credit[:])
}

func (s *Stream) Write(buf []byte) (int, error) {
	if err := s.wait(); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.wire.Send(s.channel, protocol.Data, buf); err != nil {
		return 0, err
	}
	return len(buf), nil
}

func (s *Stream) Close() error { s.cancel(); return nil }
