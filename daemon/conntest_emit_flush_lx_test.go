//go:build with_lx_command

package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
)

// lx: SPEC 139 — proxy_header is synthesized by the stage emitter when it
// sees the dial end. A client that reads slowly keeps the emitter behind the
// test: the exchange is over while the end of the dial is still queued. The
// header must be there all the same.

type slowStream struct {
	*recordingStream
	delay time.Duration
}

func (s *slowStream) Send(event *ConnectionTestProgress) error {
	time.Sleep(s.delay)
	return s.recordingStream.Send(event)
}

func TestStartConnectionTest_ProxyHeaderWithSlowStream_LX(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	service := newTypedProbeService(&probeDialer{}, C.TypeVLESS)
	stream := &slowStream{recordingStream: newRecordingStream(context.Background()), delay: 30 * time.Millisecond}
	if err := service.StartConnectionTest(&ConnectionTestRequest{Link: server.URL, OutboundTag: "node"}, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	result := stream.result()
	if result == nil || result.HttpStatus != http.StatusNoContent || result.RootCause != 0 {
		t.Fatalf("result = %v, want 204 and no root cause", result)
	}
	stages := stream.finalStages()
	dial := findStage(stages, stageDial)
	header := stageWithParent(stages, stageProxyHeader, dial.Id)
	if header == nil {
		t.Fatalf("no proxy_header under dial %d in %v", dial.Id, kindsOf(stages))
	}
	if header.Result != ConnectionTestStageResult_STAGE_NO_ACK || attrOf(header, "protocol") != C.TypeVLESS {
		t.Fatalf("proxy_header = %v, want NO_ACK protocol=vless", header)
	}
}
