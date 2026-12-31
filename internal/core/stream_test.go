package core

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"myherdr/internal/core/protocol"
)

func TestStream(t *testing.T) {
	var input, output bytes.Buffer
	server := protocol.New(bufio.NewReader(&output), &input)
	for _, f := range []struct {
		kind byte
		text string
	}{{protocol.Data, "abcdef"}, {protocol.Close, ""}} {
		if err := server.Send(9, f.kind, []byte(f.text)); err != nil {
			t.Fatal(err)
		}
	}
	s := Client{}.NewStream(t.Context(), "dev/t1", AttachOptions{})
	defer s.Close()
	s.channel = 9
	s.wire = protocol.New(bufio.NewReader(&input), &output)
	close(s.ready)
	var part [3]byte
	if _, err := io.ReadFull(s, part[:]); err != nil || string(part[:]) != "abc" {
		t.Fatal(err)
	}
	if data, err := io.ReadAll(s); err != nil || string(data) != "def" {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte("test")); err != nil {
		t.Fatal(err)
	}
	if err := s.ResizePixels(120, 40, 8, 16); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []byte{protocol.Credit, protocol.Credit, protocol.Data, protocol.Resize} {
		ch, kind, p, err := server.Receive()
		if err != nil || ch != 9 || kind != expected {
			t.Fatal(ch, kind, err)
		}
		switch kind {
		case protocol.Credit:
			if binary.LittleEndian.Uint32(p) != 3 {
				t.Fatal(p)
			}
		case protocol.Data:
			if string(p) != "test" {
				t.Fatal(p)
			}
		case protocol.Resize:
			if !bytes.Equal(p, []byte{120, 0, 40, 0}) {
				t.Fatal(p)
			}
		}
	}
}

func TestStreamRepaintFallback(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		kind        byte
		allow       bool
	}{
		{"outdated request", `{"id":2,"result":{"channel":10}}`, protocol.Data, true},
		{"wrong grid", `{"id":3,"result":{"channel":10,"terminal":{"cols":80,"rows":30}}}`, protocol.Data, true},
		{"refused", `{"id":3,"error":{"message":"offline"}}`, protocol.Data, true},
		{"closed before paint", `{"id":3,"result":{"channel":10}}`, protocol.Close, true},
		{"reading scrollback", `{"id":3,"result":{"channel":10}}`, protocol.Data, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input, output bytes.Buffer
			server := protocol.New(bufio.NewReader(&output), &input)
			server.Send(0, protocol.Data, []byte(tc.reply))
			server.Send(10, tc.kind, []byte("obsolete"))
			server.Send(9, protocol.Data, []byte("live"))
			s := Client{}.NewStream(t.Context(), "t1", AttachOptions{CanRepaint: func() bool { return tc.allow }})
			defer s.Close()
			s.wire = protocol.New(bufio.NewReader(&input), &output)
			s.grid = gridSize{120, 30, 8, 16}
			s.channel = 9
			s.other = s.receivePaint
			s.request = 3
			close(s.ready)
			var b [16]byte
			n, err := s.Read(b[:])
			if err != nil || string(b[:n]) != "live" || s.channel != 9 || s.replacement != 0 {
				t.Fatalf("read %q on %d, pending %d: %v", b[:n], s.channel, s.replacement, err)
			}
			if _, err := s.Write([]byte("key")); err != nil {
				t.Fatal(err)
			}
			for {
				ch, kind, p, err := server.Receive()
				if err != nil || ch == 9 && kind == protocol.Close {
					t.Fatal(ch, kind, err)
				}
				if kind == protocol.Data {
					if ch != 9 || string(p) != "key" {
						t.Fatal(ch, string(p))
					}
					break
				}
			}
		})
	}
}
