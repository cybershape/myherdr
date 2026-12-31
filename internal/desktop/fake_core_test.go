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
	for {
		_, _, p, err := w.Receive()
		if err != nil {
			return
		}
		var req struct {
			Method string
			Params struct {
				Terminal, On, Name string
				Cols, Rows         int
				Keep               bool
			}
		}
		if json.Unmarshal(p, &req) != nil {
			return
		}
		switch req.Method {
		case "terminal.list":
			w.Send(0, protocol.Data, []byte(`{"result":{"machines":[{"name":"dev","state":"connected"}],"terminals":[{"address":"t1","name":"shell","cwd":"~/src/myherdr","labels":{"session":"irrelevant"}},{"address":"t2","name":"worker","parent":"t1"},{"address":"dev/t1","name":"remote","cwd":"~/projects/service","labels":{"herdr.space":"s1"}}]}}`))
		case "doc.get":
			if req.Params.Name != "herdr-app" {
				return
			}
			switch req.Params.On {
			case "":
				w.Send(0, protocol.Data, []byte(`{"result":{"value":{"spaces":[{"id":"s1","name":"本地开发","tabs":[{"root":{"kind":"row","children":[{"kind":"block","content":{"terminal":"t1"}}]}}]}]}}}`))
			case "dev":
				w.Send(0, protocol.Data, []byte(`{"result":{"value":{"spaces":[{"id":"s1","name":"远程服务"}]}}}`))
			}
		case "events.subscribe":
			w.Send(0, protocol.Data, []byte(`{"result":{"seq":1,"terminals":[{"address":"t1","name":"shell","cwd":"~/src/myherdr","labels":{"session":"irrelevant"}},{"address":"t2","name":"worker","parent":"t1"},{"address":"dev/t1","name":"remote","cwd":"~/projects/service","labels":{"herdr.space":"s1"}}],"channel":11}}`))
			ch, kind, _, err := w.Receive()
			if err != nil || ch != 11 || kind != protocol.Credit {
				return
			}
			w.Send(11, protocol.Data, []byte(`{"method":"event","params":{"seq":2,"type":"status","terminal":"t2","data":{"status":{"state":"working","app":"maki","progress":0},"records":{"branch":{"state":"blocked","kind":"permission","msg":"run?"}}}}}`+"\n"))
			if os.Getenv("MYHERDR_FAKE_DROP") == "1" {
				w.Send(11, protocol.Close, nil)
				return
			}
			for {
				if _, _, _, err := w.Receive(); err != nil {
					return
				}
			}
		case "terminal.run":
			if req.Params.On == "dev" && req.Params.Keep {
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
}
