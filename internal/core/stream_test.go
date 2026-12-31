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
