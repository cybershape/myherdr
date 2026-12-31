package desktop

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"myherdr/internal/core/protocol"
)

func TestMain(m *testing.M) {
	if os.Getenv("MYHERDR_FAKE_CORE") == "1" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "server":
			fmt.Println(`{"pid":1}`)
			return
		case "connect":
			fakeCore()
			return
		}
	}
	os.Exit(m.Run())
}

func fakeCore() {
	reader := bufio.NewReader(os.Stdin)
	w := protocol.New(reader, os.Stdout)
	if _, err := reader.ReadBytes('\n'); err != nil {
		return
	}
	fmt.Println(`{"result":{}}`)
	_, _, p, err := w.Receive()
	if err != nil {
		return
	}
	var req struct {
		Method string
		Params struct {
			Terminal, On string
			Cols, Rows   int
		}
	}
	if json.Unmarshal(p, &req) != nil {
		return
	}
	switch req.Method {
	case "terminal.list":
		w.Send(0, protocol.Data, []byte(`{"result":{"machines":[{"name":"dev","state":"connected"}],"terminals":[{"address":"t1","name":"shell","cwd":"~/src/myherdr"},{"address":"dev/t1","name":"remote","cwd":"~/projects/service"}]}}`))
	case "terminal.run":
		if req.Params.On == "dev" {
			w.Send(0, protocol.Data, []byte(`{"result":{"address":"dev/t2","name":"new"}}`))
		}
	case "terminal.attach":
		if req.Params.Cols <= 0 || req.Params.Rows <= 0 {
			return
		}
		w.Send(0, protocol.Data, []byte(`{"result":{"channel":9}}`))
		w.Send(9, protocol.Data, []byte("connected to "+req.Params.Terminal+"\r\n$ "))
		for {
			ch, kind, p, err := w.Receive()
			if err != nil || kind == protocol.Close {
				return
			}
			if kind == protocol.Data && string(p) == "drop" {
				w.Send(ch, protocol.Close, []byte(`{}`))
				return
			}
			if kind == protocol.Data {
				w.Send(ch, kind, p)
			}
		}
	}
}
