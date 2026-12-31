package protocol

import (
	"bufio"
	"bytes"
	"io"
	"testing"
)

func TestFrameEncoding(t *testing.T) {
	var out bytes.Buffer
	w := New(bufio.NewReader(&out), &out)
	if err := w.Send(0x01020304, Resize, []byte{80, 0, 24, 0}); err != nil {
		t.Fatal(err)
	}
	want := []byte{4, 3, 2, 1, 3, 4, 0, 0, 0, 80, 0, 24, 0}
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("frame = %x, want %x", out.Bytes(), want)
	}
	ch, kind, p, err := w.Receive()
	if err != nil || ch != 0x01020304 || kind != Resize || !bytes.Equal(p, want[9:]) {
		t.Fatal(ch, kind, p, err)
	}
}

func TestInvalidResponse(t *testing.T) {
	for _, tc := range []struct {
		name           string
		channel        uint32
		reply, message string
	}{
		{"channel", 1, `{"result":{}}`, "invalid Core response frame"},
		{"error", 0, `{"error":{"message":"offline"}}`, "offline"},
		{"missing result", 0, `{}`, "Core did not return a result"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input bytes.Buffer
			input.WriteString(`{"result":{}}` + "\n")
			server := New(nil, &input)
			if err := server.Send(tc.channel, Data, []byte(tc.reply)); err != nil {
				t.Fatal(err)
			}
			client, err := Open(bufio.NewReader(&input), io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			if err := client.Request("terminal.list", struct{}{}, nil); err == nil || err.Error() != tc.message {
				t.Fatalf("got %v, want %s", err, tc.message)
			}
		})
	}
}
