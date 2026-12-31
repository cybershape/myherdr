package core

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"time"

	"myherdr/internal/core/protocol"
)

type AttachOptions struct {
	History    int
	Background string
	Foreground string
}

type Stream struct {
	ctx     context.Context
	cancel  context.CancelFunc
	client  Client
	options AttachOptions
	address string
	ready   chan struct{}
	channelReader
	err error
}

type channelReader struct {
	wire    *protocol.Wire
	channel uint32
	pending []byte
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

func (s *Stream) ResizePixels(cols, rows, width, height int) error {
	if s.wire == nil {
		if s.err != nil {
			return s.err
		}
		timeout := time.AfterFunc(15*time.Second, s.cancel)
		defer timeout.Stop()
		defer close(s.ready)
		var result struct{ Channel uint32 }
		params := map[string]any{
			"terminal": s.address, "cols": cols, "rows": rows, "history": s.options.History,
			"display": map[string]any{"cell": [2]int{width, height}, "bg": s.options.Background, "fg": s.options.Foreground},
		}
		s.wire, s.err = s.client.connect(s.ctx, "terminal.attach", params, &result)
		s.channel = result.Channel
		if s.err == nil && s.channel == 0 {
			s.err = errors.New("Core 未分配终端通道")
			s.wire = nil
		}
		return s.err
	}
	var size [4]byte
	binary.LittleEndian.PutUint16(size[:], uint16(cols))
	binary.LittleEndian.PutUint16(size[2:], uint16(rows))
	return s.wire.Send(s.channel, protocol.Resize, size[:])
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
			continue
		}
		switch kind {
		case protocol.Close:
			return 0, io.EOF
		case protocol.Data:
			s.pending = p
		}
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
	if err := s.wire.Send(s.channel, protocol.Data, buf); err != nil {
		return 0, err
	}
	return len(buf), nil
}

func (s *Stream) Close() error { s.cancel(); return nil }
