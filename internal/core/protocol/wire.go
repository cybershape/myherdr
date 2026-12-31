package protocol

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"sync"
)

const (
	Data byte = iota
	Credit
	Close
	Resize
	SizeControl byte = 7
)

type Wire struct {
	Features  []string
	reader    *bufio.Reader
	writer    io.Writer
	mu        sync.Mutex
	requestID int
}

func New(reader *bufio.Reader, writer io.Writer) *Wire {
	return &Wire{reader: reader, writer: writer}
}

func (w *Wire) Send(ch uint32, kind byte, p []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	var header [9]byte
	binary.LittleEndian.PutUint32(header[:], ch)
	header[4] = kind
	binary.LittleEndian.PutUint32(header[5:], uint32(len(p)))
	if _, err := w.writer.Write(header[:]); err != nil {
		return err
	}
	_, err := w.writer.Write(p)
	return err
}

func (w *Wire) Receive() (uint32, byte, []byte, error) {
	var header [9]byte
	if _, err := io.ReadFull(w.reader, header[:]); err != nil {
		return 0, 0, nil, err
	}
	length := binary.LittleEndian.Uint32(header[5:])
	if length > 32<<20 {
		return 0, 0, nil, errors.New("Core data frame is too large")
	}
	p := make([]byte, length)
	_, err := io.ReadFull(w.reader, p)
	return binary.LittleEndian.Uint32(header[:]), header[4], p, err
}

type reply struct {
	Result json.RawMessage
	Error  *struct{ Message string }
}

func decodeReply(p []byte, out any) error {
	var r reply
	if err := json.Unmarshal(p, &r); err != nil {
		return err
	}
	if r.Error != nil {
		return errors.New(r.Error.Message)
	}
	if len(r.Result) == 0 {
		return errors.New("Core did not return a result")
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(r.Result, out)
}

func Open(reader *bufio.Reader, writer io.Writer) (*Wire, error) {
	w := New(reader, writer)
	if _, err := io.WriteString(w.writer, `{"jsonrpc":"2.0","id":0,"method":"hello","params":{"framed":true}}`+"\n"); err != nil {
		return nil, err
	}
	hello, err := w.reader.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var result struct{ Features []string }
	if err := decodeReply(hello, &result); err != nil {
		return nil, err
	}
	w.Features = result.Features
	return w, nil
}

func (w *Wire) BeginRequest(method string, params any) (int, error) {
	w.requestID++
	p, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": w.requestID, "method": method, "params": params})
	if err != nil {
		return 0, err
	}
	return w.requestID, w.Send(0, Data, p)
}

func (w *Wire) Request(method string, params any, out any) error {
	if _, err := w.BeginRequest(method, params); err != nil {
		return err
	}
	ch, kind, p, err := w.Receive()
	if err != nil {
		return err
	}
	if ch != 0 || kind != Data {
		return errors.New("invalid Core response frame")
	}
	return decodeReply(p, out)
}
