package libbox

import (
	"context"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
)

// StartSTUNTestWithStages is StartSTUNTest that also delivers the stages of a
// routed test (SPEC 139 §3.5): with an empty outboundTag the test goes through
// the router and every stage goes to OnStage; with a tag it runs directly on
// that outbound, as upstream, with no stages. A failure of the test arrives in
// OnResult (Error, RootCause); OnError is a transport failure of the stream.
// Cancelling the session is silent.
func (c *CommandClient) StartSTUNTestWithStages(server string, outboundTag string, handler STUNTestStagesHandler) (*STUNTestSession, error) {
	client, parentCtx, err := c.getClientForCall()
	if err != nil {
		return nil, E.Cause(err, "start stun test")
	}

	streamCtx, cancel := context.WithCancel(parentCtx)
	session := &STUNTestSession{
		streamSession: streamSession{
			ctx:       streamCtx,
			cancel:    cancel,
			closeDone: make(chan struct{}),
		},
	}

	stream, err := client.StartSTUNTest(streamCtx, &daemon.STUNTestRequest{
		Server:      server,
		OutboundTag: outboundTag,
	})
	if err != nil {
		cancel()
		if c.standalone {
			c.closeConnection()
		}
		return nil, E.Cause(err, "start stun test")
	}

	standalone := c.standalone
	go func() {
		defer func() {
			close(session.closeDone)
			if standalone {
				c.closeConnection()
			}
		}()
		for {
			event, recvErr := stream.Recv()
			if recvErr != nil {
				if session.ctx.Err() != nil {
					return
				}
				handler.OnError(E.Cause(recvErr, "stun test recv").Error())
				return
			}
			deliverSTUNTestStagesEvent(event, handler)
			if event.IsFinal {
				return
			}
		}
	}()

	return session, nil
}

// deliverSTUNTestStagesEvent hands one stream message to the handler.
func deliverSTUNTestStagesEvent(event *daemon.STUNTestProgress, handler STUNTestStagesHandler) {
	if stage := event.GetStage(); stage != nil {
		// The progress fields of this message only repeat the last progress.
		handler.OnStage(connectionTestStageFromGRPC(stage))
		return
	}
	if !event.IsFinal {
		handler.OnProgress(stunTestProgressFromGRPC(event))
		return
	}
	handler.OnResult(&STUNTestStagesResult{
		ExternalAddr:     event.ExternalAddr,
		LatencyMs:        event.LatencyMs,
		NATMapping:       event.NatMapping,
		NATFiltering:     event.NatFiltering,
		NATTypeSupported: event.NatTypeSupported,
		Error:            event.Error,
		Routed:           event.Routed,
		RootCause:        int32(event.RootCause),
		StagesTruncated:  event.StagesTruncated,
	})
}
