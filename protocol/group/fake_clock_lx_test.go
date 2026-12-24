// lx:begin SPEC 019, SPEC 168 the fake clock of the group tests

package group

import (
	"bufio"
	"net"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// probeTestLink is the link of the probes that fakeProbeConn answers.
const probeTestLink = "http://probe.test/generate_204"

// onFakeClock runs test on the clock of testing/synctest: it moves only while every
// goroutine of the test waits, so a stall of the machine changes neither a measured
// delay nor the order of the events. The members must dial fakeProbeConn, a wait for
// a real socket would hold the clock.
//
// The fake clock starts in the year 2000, before rrClockBase; it is moved past every
// mark handed out so far, and the last mark is put back for the tests on the real clock.
func onFakeClock(t *testing.T, test func(t *testing.T)) {
	t.Helper()
	last := rrLastMark.Load()
	defer rrLastMark.Store(last)
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(rrClockBase.Round(0).Add(time.Duration(last) + time.Hour)))
		fakeProbeEnds.take()
		t.Cleanup(func() {
			time.Sleep(time.Minute) // a run the test did not wait for comes to its end
			for _, end := range fakeProbeEnds.take() {
				end.Close()
			}
		})
		test(t)
	})
}

// fakeProbeEnds are the far ends of the connections of the running test: a test that
// leaves its connection open must not leave the goroutine behind it.
var fakeProbeEnds probeEnds

type probeEnds struct {
	access sync.Mutex
	ends   []net.Conn
}

func (p *probeEnds) add(end net.Conn) {
	p.access.Lock()
	defer p.access.Unlock()
	p.ends = append(p.ends, end)
}

func (p *probeEnds) take() []net.Conn {
	p.access.Lock()
	defer p.access.Unlock()
	ends := p.ends
	p.ends = nil
	return ends
}

// fakeProbeConn is a connection in memory whose far end answers every request
// with 204.
func fakeProbeConn() net.Conn {
	client, server := net.Pipe()
	fakeProbeEnds.add(server)
	go func() {
		defer server.Close()
		reader := bufio.NewReader(server)
		for {
			request, err := http.ReadRequest(reader)
			if err != nil {
				return
			}
			request.Body.Close()
			_, err = server.Write([]byte("HTTP/1.1 204 No Content\r\n\r\n"))
			if err != nil {
				return
			}
		}
	}()
	return client
}

// lx:end SPEC 019, SPEC 168
