// Package freeport gives the tests ports to listen on.
//
// A port asked from the system with ":0" and released is the next one the system
// may hand out: another socket of the tests, an outgoing connection included, gets
// it before the server under test does. The ports here lie below those the systems
// hand out by themselves, and every process of `go test` has a block of its own.
package freeport

import (
	"net"
	"os"
	"strconv"
	"sync"
	"testing"
)

const (
	firstPort = 10000
	blockSize = 500
	blocks    = 40
)

var (
	access sync.Mutex
	block  net.Listener // on the first port of the block, held until the process ends
	base   int
	last   int
)

// Get returns a port free for TCP and UDP. It comes again only after all the
// others of the block.
func Get(t testing.TB) int {
	t.Helper()
	access.Lock()
	defer access.Unlock()
	for i := 0; block == nil && i < blocks; i++ {
		base = firstPort + (os.Getpid()+i)%blocks*blockSize
		block, _ = net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(base)))
	}
	if block == nil {
		t.Fatal("no free block of ports")
	}
	for range blockSize - 1 {
		last = last%(blockSize-1) + 1
		if isFree(base + last) {
			return base + last
		}
	}
	t.Fatal("no free port")
	return 0
}

// isFree asks for 127.0.0.1 apart: some systems give all the addresses next to it.
func isFree(port int) bool {
	for _, host := range []string{"", "127.0.0.1"} {
		address := net.JoinHostPort(host, strconv.Itoa(port))
		listener, err := net.Listen("tcp", address)
		if err != nil {
			return false
		}
		listener.Close()
		conn, err := net.ListenPacket("udp", address)
		if err != nil {
			return false
		}
		conn.Close()
	}
	return true
}
