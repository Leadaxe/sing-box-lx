package masque

import (
	"context"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
)

// datagramQueueLx is the receive side of a datagram stream with a queue in
// front of it: quic-go keeps 32 datagrams per stream and drops the rest, less
// than one burst of a download (lx: SPEC 110 §14). A free place costs a slice
// header, not a packet.
type datagramQueueLx struct {
	transportHTTP.DatagramStream
	queue chan []byte
}

// loopDatagramLx runs loopDatagram of a client over the queue. A session of the
// server, and a client without lx.masque.receive_queue, read the stream directly,
// as upstream does. It returns after both goroutines have ended.
func (s *session) loopDatagramLx() {
	current, isClient := s.handler.(*clientSession)
	if !isClient || current.client.lx.ReceiveQueue <= 0 {
		s.loopDatagram()
		return
	}
	queue := &datagramQueueLx{
		DatagramStream: s.datagrams,
		queue:          make(chan []byte, current.client.lx.ReceiveQueue),
	}
	go queue.fill(s.ctx, s.cancel)
	// s.datagrams is read by writers at the same time, so the queue goes into a
	// session of its own that has only what loopDatagram uses.
	receiver := &session{
		ctx:            s.ctx,
		cancel:         s.cancel,
		datagrams:      queue,
		handler:        s.handler,
		packetHeadroom: s.packetHeadroom,
	}
	receiver.loopDatagram()
	// The receiver ends only when the session is over; wait for fill to see it.
	for range queue.queue {
	}
}

// fill never waits for the delivery: with the queue full the datagram is dropped.
func (q *datagramQueueLx) fill(ctx context.Context, cancel context.CancelCauseFunc) {
	defer close(q.queue)
	for {
		datagram, err := q.DatagramStream.ReceiveDatagram(ctx)
		if err != nil {
			cancel(err)
			return
		}
		select {
		case q.queue <- datagram:
		default:
		}
	}
}

// ReceiveDatagram returns the next datagram of the queue. Once the session is
// over the rest of the queue is not delivered.
func (q *datagramQueueLx) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	datagram, loaded := <-q.queue
	if !loaded || ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	return datagram, nil
}
