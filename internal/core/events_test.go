package core

import (
	"bufio"
	"bytes"
	"testing"

	"myherdr/internal/core/protocol"
)

func TestEventStream(t *testing.T) {
	var input, output bytes.Buffer
	server := protocol.New(nil, &input)
	chunks := []string{
		`{"method":"event","params":{"seq":6,"type":"status","terminal":"dev/t2","data":{"status":{"app":"maki","state":"wor`,
		`king","progress":0},"records":{"build":{"state":"done"}}}}}
{"method":"heartbeat","params":{}}
{"method":"missed","params":{"seq":10,"terminals":[{"address":"dev/t2","title":"恢复","keep":true,"status":"idle"}]}}
{"method":"event","params":{"seq":9,"type":"title","terminal":"dev/t2","data":{"title":"旧"}}}
{"method":"event","params":{"seq":11,"type":"status","terminal":"dev/t2","data":{"status":null,"records":{}}}}
{"method":"event","params":{"seq":12,"type":"turn","terminal":"dev/t2","data":{"turn":7}}}
{"method":"event","params":{"seq":13,"type":"labels","terminal":"dev/t2","data":{"labels":{"herdr.seen":"6"}}}}
{"method":"event","params":{"seq":14,"type":"labels","terminal":"dev/t2","data":{"record":{"address":"dev/t2","turn":7,"status":{"state":"done"},"labels":{"herdr.seen":"7"}}}}}
{"method":"event","params":{"seq":15,"type":"foreground","terminal":"dev/t2","data":{"name":"vim","cwd":"/src"}}}
{"method":"event","params":{"seq":16,"type":"doc"}}
`,
	}
	for _, chunk := range chunks {
		if err := server.Send(8, protocol.Data, []byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	if err := server.Send(8, protocol.Close, nil); err != nil {
		t.Fatal(err)
	}
	r := &channelReader{wire: protocol.New(bufio.NewReader(&input), &output), channel: 8}
	var events []Event
	if err := readEvents(r, 5, func(e Event) { events = append(events, e) }, nil); err != nil {
		t.Fatal(err)
	}
	if len(events) != 8 || events[7].Type != "doc" || events[3].Data.Turn != 7 || events[4].Data.Labels["herdr.seen"] != "6" || events[5].Type != "record" || events[5].Data.Turn != 7 || events[5].Data.Labels["herdr.seen"] != "7" || events[6].Data.Cwd != "/src" {
		t.Fatal(events)
	}
	first := events[0]
	if first.Terminal != "dev/t2" || first.Data.Records["build"].State != "done" || first.Data.Status.Progress == nil || *first.Data.Status.Progress != 0 {
		t.Fatal(first)
	}
	if events[1].Type != "snapshot" || len(events[1].Terminals) != 1 || !events[1].Terminals[0].Keep || events[1].Terminals[0].Status.State != "idle" || events[2].Data.Status.State != "" {
		t.Fatal(events)
	}
}
